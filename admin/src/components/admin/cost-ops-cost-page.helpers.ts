/**
 * 成本运维页（cost-ops-cost-page）的纯函数 helpers。
 *
 * 职责：
 * - 定义成本图表相关的纯数据类型（datum/bar/point/tick/geometry 等）
 * - 提供时区处理（上海时区）、时间窗参数构造、坐标轴与桶标签格式化
 * - 计算 SVG 图表几何（柱+折线组合图），供页面直接渲染
 *
 * 设计说明：
 * - 本文件为纯函数，无副作用，便于单元测试（见 __tests__/cost-ops-cost-page.helpers.test.ts）
 * - 所有时间均按 Asia/Shanghai 时区处理，与后端成本聚合时区一致
 */
import dayjs, { type Dayjs } from 'dayjs';
import type { CostTimeseriesPoint } from '@/types/kb';

/** 成本查看模式：day=按天（小时桶）/ month=按月（日桶） */
export type CostViewMode = 'day' | 'month';
/** 成本展示模式：chart=图表 / list=列表 */
export type CostDisplayMode = 'chart' | 'list';

/** 成本时间窗查询参数。传递给后端成本时序接口。 */
export type CostWindowParams = {
  /** 窗口起始时间（ISO 字符串，带上海时区偏移） */
  start_time: string;
  /** 窗口结束时间（ISO 字符串，带上海时区偏移） */
  end_time: string;
  /** 聚合桶大小：1h=小时桶（day 模式）/ 1d=日桶（month 模式） */
  bucket: '1h' | '1d';
  /** 时区，固定为上海时区 */
  tz: 'Asia/Shanghai';
};

/** 成本图表原始数据点（由后端时序点转换而来）。 */
export type CostChartDatum = {
  /** 时间桶标识 */
  bucket: string;
  /** 展示标签 */
  label: string;
  /** 数值（成本） */
  value: number;
  /** 每千次查询 token 数 */
  tokensPer1KQueries?: number;
  /** 平均每查询 token 数 */
  avgTokensPerQuery?: number;
};

/** 成本图表柱子几何（SVG 坐标）。 */
export type CostChartBar = {
  x: number;
  y: number;
  width: number;
  height: number;
  label: string;
  value: number;
};

/** 成本图表折线点几何（SVG 坐标）。 */
export type CostChartPoint = {
  x: number;
  y: number;
  label: string;
  value: number;
};

/** 成本图表 X 轴刻度。 */
export type CostChartTick = {
  x: number;
  label: string;
  /** 是否显示该刻度（稀疏化避免重叠） */
  show: boolean;
};

/** 成本图表命中区域（用于鼠标悬停 tooltip 命中检测）。 */
export type CostChartHitArea = {
  x: number;
  y: number;
  width: number;
  height: number;
  label: string;
  value: number;
};

/** 成本图表完整几何信息（柱+折线+刻度+命中区）。 */
export type CostChartGeometry = {
  width: number;
  height: number;
  plotLeft: number;
  plotRight: number;
  plotTop: number;
  plotBottom: number;
  /** 基线 Y（value=0 对应的 y 坐标） */
  baselineY: number;
  maxValue: number;
  yTicks: number[];
  xTicks: CostChartTick[];
  bars: CostChartBar[];
  points: CostChartPoint[];
  hitAreas: CostChartHitArea[];
  /** 折线 SVG path（平滑曲线） */
  linePath: string;
};

/** 上海时区标识。成本聚合按此时区分桶。 */
export const SHANGHAI_TZ = 'Asia/Shanghai';
/** 上海时区偏移量（ISO 字符串后缀）。 */
const SHANGHAI_OFFSET = '+08:00';

/**
 * 取指定日期在上海时区下的年/月/日各部分。
 *
 * 使用 Intl.DateTimeFormat 指定 timeZone 获取日历字段，
 * 避免 dayjs 默认本地时区导致的偏移。默认取当前时刻。
 */
function getShanghaiCalendarParts(date = new Date()) {
  const formatter = new Intl.DateTimeFormat('en-CA', {
    timeZone: SHANGHAI_TZ,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  });
  const parts = formatter.formatToParts(date);

  const partValue = (type: 'year' | 'month' | 'day') =>
    parts.find((part) => part.type === type)?.value ?? '';

  return {
    year: partValue('year'),
    month: partValue('month'),
    day: partValue('day'),
  };
}

/**
 * 取成本页默认选中日期（上海时区今天的 dayjs 对象）。
 * 用于页面初始化时定位到当天，避免本地时区偏移导致跨日。
 */
export function getDefaultCostSelectedDate(now = new Date()): Dayjs {
  const { year, month, day } = getShanghaiCalendarParts(now);
  return dayjs(`${year}-${month}-${day}`);
}

/**
 * 根据查看模式与选中日期构造成本时间窗查询参数。
 *
 * - month 模式：覆盖选中月的整月（1 号 00:00 ~ 月末 23:59），日桶
 * - day 模式：覆盖选中日的整天（00:00 ~ 23:59），小时桶
 * 时间均带上海时区偏移，与后端聚合时区一致。
 * selectedDate 无效时回退到今天。
 */
export function buildCostWindowParams(
  viewMode: CostViewMode,
  selectedDate: Dayjs
): CostWindowParams {
  const anchor = selectedDate.isValid() ? selectedDate : getDefaultCostSelectedDate();
  if (viewMode === 'month') {
    const monthStart = anchor.startOf('month');
    const monthEnd = anchor.endOf('month');
    return {
      start_time: `${monthStart.format('YYYY-MM-DD')}T00:00:00${SHANGHAI_OFFSET}`,
      end_time: `${monthEnd.format('YYYY-MM-DD')}T23:59:59.999999999${SHANGHAI_OFFSET}`,
      bucket: '1d',
      tz: SHANGHAI_TZ,
    };
  }

  return {
    start_time: `${anchor.format('YYYY-MM-DD')}T00:00:00${SHANGHAI_OFFSET}`,
    end_time: `${anchor.format('YYYY-MM-DD')}T23:59:59.999999999${SHANGHAI_OFFSET}`,
    bucket: '1h',
    tz: SHANGHAI_TZ,
  };
}

/**
 * 格式化成本 Y 轴刻度标签（自适应单位）。
 *
 * 量级分层：>=1M 显示 M、>=1K 显示 K、>=1 保留 2 位小数，
 * 更小值逐步增加小数位（3~4 位），保证小额成本可读。
 * 非正或非有限值统一显示 '0'。
 */
export function formatCostAxisLabel(value: number): string {
  if (!Number.isFinite(value) || value <= 0) {
    return '0';
  }
  if (value >= 1000000) {
    return `${(value / 1000000).toFixed(1)}M`;
  }
  if (value >= 1000) {
    return `${(value / 1000).toFixed(1)}K`;
  }
  if (value >= 1) {
    return value.toFixed(2);
  }
  if (value >= 0.01) {
    return value.toFixed(3);
  }
  return value.toFixed(4);
}

/**
 * 格式化成本时间桶标签。
 *
 * month 模式显示 MM-DD（日桶），day 模式显示 HH:mm（小时桶）。
 * 解析失败的桶原样返回，避免异常导致整图无标签。
 */
export function formatCostBucketLabel(bucket: string, viewMode: CostViewMode): string {
  const parsed = dayjs(bucket);
  if (!parsed.isValid()) {
    return bucket;
  }
  return viewMode === 'month' ? parsed.format('MM-DD') : parsed.format('HH:mm');
}

/**
 * 构造成本列表行数据。
 *
 * 过滤掉成本为 0 的桶，并按时间倒序排列（最新在前），
 * 供列表视图直接渲染。
 */
export function buildCostListRows(items: CostTimeseriesPoint[]): CostTimeseriesPoint[] {
  return [...items]
    .filter((item) => (item.total_estimated_cost ?? 0) > 0)
    .sort((left, right) => dayjs(right.bucket).valueOf() - dayjs(left.bucket).valueOf());
}

/**
 * 构造平滑折线 SVG path（三次贝塞尔）。
 *
 * - 空数组返回空字符串
 * - 单点退化为 M 命令（仅移动笔触）
 * - 多点：相邻点间用控制点 X 取中点的三次贝塞尔连接，
 *   形成水平方向平滑、垂直方向陡变的平滑曲线
 */
function buildSmoothLinePath(points: CostChartPoint[]): string {
  if (points.length === 0) {
    return '';
  }
  if (points.length === 1) {
    return `M ${points[0].x} ${points[0].y}`;
  }

  let path = `M ${points[0].x} ${points[0].y}`;
  for (let index = 0; index < points.length - 1; index += 1) {
    const current = points[index];
    const next = points[index + 1];
    // 控制点 X 取两点中点，Y 分别保持各自端点高度，形成平滑曲线
    const controlX = (current.x + next.x) / 2;
    path += ` C ${controlX} ${current.y}, ${controlX} ${next.y}, ${next.x} ${next.y}`;
  }
  return path;
}

/**
 * 计算成本图表完整几何（柱+折线+刻度+命中区）。
 *
 * 画布固定 960×360，绘图区内边距 plotLeft/Right/Top/Bottom。
 * - 柱与折线点共享 X 中心（slot 中点），柱宽取 slot 宽度的 42%（夹在 8~24px 之间）
 * - Y 轴按 maxValue 线性映射到 plotHeight，全 0 时 safeMaxValue=1 避免 NaN
 * - X 轴刻度稀疏化：超过 6 个数据点时按 tickStep 间隔显示，避免重叠
 * - 命中区按 slot 宽度铺满，供鼠标悬停 tooltip 命中检测
 * - 折线 path 由 buildSmoothLinePath 生成平滑曲线
 */
export function buildCostChartGeometry(data: CostChartDatum[]): CostChartGeometry {
  // 画布尺寸与绘图区内边距（固定值，需与 <svg viewBox> 一致）
  const width = 960;
  const height = 360;
  const plotLeft = 64;
  const plotRight = 32;
  const plotTop = 24;
  const plotBottom = 44;
  const plotWidth = width - plotLeft - plotRight;
  const plotHeight = height - plotTop - plotBottom;
  // 基线 Y：value=0 对应的 y 坐标（绘图区底部）
  const baselineY = plotTop + plotHeight;
  const values = data.map((item) => item.value);
  const maxValue = Math.max(...values, 0);
  // 全 0 时强制为 1，避免除零导致 y 为 NaN
  const safeMaxValue = maxValue > 0 ? maxValue : 1;
  // 每个 slot 的宽度（数据点均匀分布在绘图区宽度上）
  const slotWidth = data.length > 0 ? plotWidth / data.length : plotWidth;
  // 柱宽：slot 的 42%，夹在 8~24px 之间避免过窄或过宽
  const barWidth = Math.max(Math.min(slotWidth * 0.42, 24), 8);
  // X 轴可见刻度上限，超过则稀疏化
  const visibleTickCount = 6;
  const tickStep = data.length <= visibleTickCount ? 1 : Math.ceil(data.length / visibleTickCount);

  // 折线点：X 为 slot 中点，Y 按 value/maxValue 映射到绘图区高度
  const points = data.map((item, index) => {
    const centerX = plotLeft + slotWidth * index + slotWidth / 2;
    const y = baselineY - (item.value / safeMaxValue) * plotHeight;
    return {
      x: centerX,
      y,
      label: item.label,
      value: item.value,
    };
  });

  // 柱子：以折线点 X 为中心，高度按 value/maxValue 映射
  const bars = data.map((item, index) => {
    const point = points[index];
    const barHeight = item.value > 0 ? (item.value / safeMaxValue) * plotHeight : 0;
    return {
      x: point.x - barWidth / 2,
      y: baselineY - barHeight,
      width: barWidth,
      height: barHeight,
      label: item.label,
      value: item.value,
    };
  });

  // X 轴刻度：首尾与按 tickStep 间隔的刻度显示，其余隐藏
  const xTicks = data.map((item, index) => ({
    x: points[index]?.x ?? plotLeft,
    label: item.label,
    show: index === 0 || index === data.length - 1 || index % tickStep === 0,
  }));

  // 命中区：按 slot 宽度铺满绘图区，供鼠标悬停 tooltip 命中检测
  const hitAreas = data.map((item, index) => ({
    x: plotLeft + slotWidth * index,
    y: plotTop,
    width: slotWidth,
    height: plotHeight,
    label: item.label,
    value: item.value,
  }));

  // Y 轴刻度：0 ~ maxValue 均分 5 档，倒序使最大值在上
  const yTicks = Array.from({ length: 5 }, (_, index) => (safeMaxValue / 4) * index).reverse();

  return {
    width,
    height,
    plotLeft,
    plotRight,
    plotTop,
    plotBottom,
    baselineY,
    maxValue: safeMaxValue,
    yTicks,
    xTicks,
    bars,
    points,
    hitAreas,
    linePath: buildSmoothLinePath(points),
  };
}
