#!/usr/bin/env python3
"""
本地预下载脚本 - 在构建 Docker 前运行此脚本下载模型和依赖

使用方法:
    python prepare_offline.py
"""

import os
import sys
import subprocess
import venv
import shutil
import re

def main():
    print("=" * 60)
    print("  开始预下载离线包")
    print("=" * 60)
    
    # 设置基础目录
    script_dir = os.path.dirname(os.path.abspath(__file__))
    os.chdir(script_dir)
    
    # 创建缓存目录
    cache_dir = os.path.join(script_dir, "cache")
    if not os.path.exists(cache_dir):
        os.makedirs(cache_dir)
        print(f"创建缓存目录: {cache_dir}")

    tmp_dir = os.getenv("OFFLINE_TMP_DIR", os.path.join(cache_dir, "tmp"))
    os.makedirs(tmp_dir, exist_ok=True)

    base_env = os.environ.copy()
    base_env["PIP_DISABLE_PIP_VERSION_CHECK"] = "1"
    base_env["TMPDIR"] = tmp_dir
    base_env["TEMP"] = tmp_dir
    base_env["TMP"] = tmp_dir
    base_env["PIP_CACHE_DIR"] = os.path.join(cache_dir, "pip_install_cache")
    os.makedirs(base_env["PIP_CACHE_DIR"], exist_ok=True)

    try:
        tmp_free = shutil.disk_usage(tmp_dir).free
        cache_free = shutil.disk_usage(cache_dir).free
        if tmp_free < 2 * 1024 * 1024 * 1024:
            print(f"  [FAIL] 临时目录可用空间不足: {tmp_dir}")
            print("  建议: 设置环境变量 OFFLINE_TMP_DIR 指向一个空间更大的磁盘目录后重试")
            sys.exit(1)
        if cache_free < 8 * 1024 * 1024 * 1024:
            print(f"  [FAIL] 缓存目录可用空间不足: {cache_dir}")
            print("  建议: 清理磁盘空间或把项目/缓存移动到空间更大的磁盘后重试")
            sys.exit(1)
    except Exception:
        pass
    
    print()
    
    # ========== 第一步：安装本地运行和下载所需的依赖 ==========
    print("[1/3] 检查本地 Python 环境...")
    requirements_file = os.path.join(script_dir, "requirements.txt")
    venv_dir = os.path.join(cache_dir, ".venv_prepare_offline")
    if os.name == "nt":
        venv_python = os.path.join(venv_dir, "Scripts", "python.exe")
    else:
        venv_python = os.path.join(venv_dir, "bin", "python")

    try:
        if not os.path.exists(venv_python):
            print(f"  创建本地虚拟环境: {venv_dir}")
            venv.EnvBuilder(with_pip=True).create(venv_dir)
    except Exception as e:
        print(f"  [FAIL] 创建虚拟环境失败: {e}")
        sys.exit(1)

    def _can_import(module_name: str) -> bool:
        try:
            subprocess.check_call([venv_python, "-c", f"import {module_name}"], env=base_env)
            return True
        except Exception:
            return False

    def _run_pip_download(extra_args):
        return subprocess.run([
            sys.executable, "-m", "pip", "download",
            "--dest", pip_cache_dir,
            "--platform", "manylinux2014_x86_64",
            "--python-version", "310",
            "--implementation", "cp",
            "--abi", "cp310",
            "--only-binary=:all:",
            "--progress-bar", "raw",
            "--timeout", "120",
            "--retries", "8",
            "--resume-retries", "8",
            "-i", "https://mirrors.aliyun.com/pypi/simple/",
            "--trusted-host", "mirrors.aliyun.com",
        ] + extra_args, env=base_env, text=True)

    def _list_cached_wheels():
        if not os.path.isdir(pip_cache_dir):
            return []
        return [name for name in os.listdir(pip_cache_dir) if name.endswith(".whl")]

    def _parse_pinned_versions(requirements_path: str):
        pinned = {}
        if not os.path.isfile(requirements_path):
            return pinned
        with open(requirements_path, "r", encoding="utf-8") as f:
            for raw_line in f:
                line = raw_line.strip()
                if not line or line.startswith("#") or "==" not in line:
                    continue
                package_name, version = line.split("==", 1)
                pinned[package_name.strip().lower()] = version.strip()
        return pinned

    def _prune_stale_wheels(requirements_path: str):
        if not os.path.isdir(pip_cache_dir):
            return []

        pinned_versions = _parse_pinned_versions(requirements_path)
        if not pinned_versions:
            return []

        wheel_name_pattern = re.compile(r"^(?P<name>.+?)-(?P<version>\d[^-]*)-")
        removed_files = []
        for file_name in os.listdir(pip_cache_dir):
            if not file_name.endswith(".whl"):
                continue
            match = wheel_name_pattern.match(file_name)
            if not match:
                continue
            package_name = match.group("name").replace("_", "-").lower()
            version = match.group("version")
            expected_version = pinned_versions.get(package_name)
            if expected_version and version != expected_version:
                file_path = os.path.join(pip_cache_dir, file_name)
                try:
                    os.remove(file_path)
                    removed_files.append(file_name)
                except OSError as e:
                    print(f"  [WARN] 清理旧 wheel 失败: {file_path}: {e}")
        return removed_files

    def _run_offline_validation(find_links_dir):
        return subprocess.run([
            sys.executable, "-m", "pip", "install",
            "--dry-run",
            "--ignore-installed",
            "--target", os.path.join(cache_dir, "dry_run_target"),
            "--platform", "manylinux2014_x86_64",
            "--python-version", "310",
            "--implementation", "cp",
            "--abi", "cp310",
            "--only-binary=:all:",
            "--no-index",
            "--find-links", find_links_dir,
            "-r", pip_download_requirements,
        ], env=base_env, text=True, capture_output=True)

    def _rebuild_runtime_wheel_subset(requirements_path: str, source_dir: str, dest_dir: str):
        if os.path.isdir(dest_dir):
            shutil.rmtree(dest_dir)
        os.makedirs(dest_dir, exist_ok=True)

        result = subprocess.run([
            sys.executable, "-m", "pip", "download",
            "--dest", dest_dir,
            "--platform", "manylinux2014_x86_64",
            "--python-version", "310",
            "--implementation", "cp",
            "--abi", "cp310",
            "--only-binary=:all:",
            "--no-index",
            "--find-links", source_dir,
            "-r", requirements_path,
        ], env=base_env, text=True, capture_output=True)

        if result.returncode != 0:
            combined_output = (result.stdout or "") + "\n" + (result.stderr or "")
            raise RuntimeError("无法生成精简离线 wheel 子集:\n" + combined_output.strip())

        return [name for name in os.listdir(dest_dir) if name.endswith(".whl")]

    def _extract_missing_requirement(output_text: str):
        patterns = [
            r"No matching distribution found for ([^\r\n]+)",
            r"Could not find a version that satisfies the requirement ([^\r\n]+)",
        ]
        for pattern in patterns:
            match = re.search(pattern, output_text)
            if match:
                return match.group(1).strip()
        return None
    
    try:
        if _can_import("modelscope"):
            print("  [OK] modelscope 已存在，跳过安装")
        else:
            print("  正在安装本地依赖 (仅 modelscope，用于下载模型)...")
            subprocess.check_call([
                venv_python, "-m", "pip", "install",
                "--no-cache-dir",
                "-i", "https://mirrors.aliyun.com/pypi/simple/",
                "--trusted-host", "mirrors.aliyun.com",
                "modelscope>=1.37.1",
            ], env=base_env)
            print("  [OK] modelscope 安装完成")
    except Exception as e:
        print(f"  [FAIL] 本地依赖安装失败: {e}")
        try:
            tmp_free = shutil.disk_usage(tmp_dir).free
            cache_free = shutil.disk_usage(cache_dir).free
            print(f"  提示: 临时目录 {tmp_dir} 可用空间: {tmp_free / (1024**3):.2f} GB")
            print(f"  提示: 缓存目录 {cache_dir} 可用空间: {cache_free / (1024**3):.2f} GB")
        except Exception:
            pass
        print("  提示: 如果看到 No space left on device，请设置 OFFLINE_TMP_DIR 到空间更大的磁盘目录后重试")
        sys.exit(1)
    
    print()
    
    # ========== 第二步：下载模型 ==========
    print("[2/3] 预下载模型到本地缓存...")
    local_model_dir = os.path.join(cache_dir, "model")
    model_name = "BAAI/bge-reranker-base"

    try:
        print("  使用 ModelScope 官方镜像源: https://www.modelscope.cn/models/BAAI/bge-reranker-base")
        download_code = (
            "from modelscope.hub.snapshot_download import snapshot_download\n"
            f"model_dir = snapshot_download({model_name!r}, local_dir={local_model_dir!r})\n"
            "print(model_dir)\n"
        )
        model_dir = subprocess.check_output([venv_python, "-c", download_code], text=True, env=base_env).strip()
        print(f"  [OK] 模型下载成功: {model_dir}")
    except Exception as e:
        print(f"  [FAIL] ModelScope 下载失败: {e}")
        sys.exit(1)

    required_model_files = [
        os.path.join(local_model_dir, "config.json"),
        os.path.join(local_model_dir, "tokenizer_config.json"),
        os.path.join(local_model_dir, "special_tokens_map.json"),
    ]
    required_weight_files = [
        os.path.join(local_model_dir, "model.safetensors"),
        os.path.join(local_model_dir, "pytorch_model.bin"),
    ]
    missing_model_files = [p for p in required_model_files if not os.path.isfile(p)]
    if missing_model_files:
        print("  [FAIL] 模型目录缺少关键配置文件，下载不完整:")
        for item in missing_model_files:
            print(f"    - {item}")
        sys.exit(1)
    if not any(os.path.isfile(p) for p in required_weight_files):
        print("  [FAIL] 模型目录缺少权重文件，下载不完整")
        sys.exit(1)
    print("  [OK] 模型关键文件检查通过")
    
    print()
    
    # ========== 第三步：下载 pip wheel 包 ==========
    print("[3/3] 预下载 pip wheel 包缓存...")
    pip_cache_dir = os.path.join(cache_dir, "pip_cache")
    pip_runtime_cache_dir = os.path.join(cache_dir, "pip_runtime_cache")
    
    if not os.path.exists(pip_cache_dir):
        os.makedirs(pip_cache_dir)

    pip_download_requirements = requirements_file
    
    try:
        print("  正在下载 pip 依赖包...")
        print("  提示: 这里通常会下载 Linux 版 torch wheel，文件较大，耗时较长。")
        print("  提示: 下面的 Progress x of y 表示真实下载进度，不是卡死。")
        cached_wheels = _list_cached_wheels()
        if not cached_wheels:
            print("  当前缓存为空，先执行一次批量下载...")
            batch_result = _run_pip_download(["-r", pip_download_requirements])
            if batch_result.returncode != 0:
                print("  [WARN] 首次批量下载未完整成功，开始根据缺失项自动补齐...")
                if batch_result.stdout:
                    print(batch_result.stdout)
                if batch_result.stderr:
                    print(batch_result.stderr)
        else:
            print(f"  检测到已有缓存 wheel 数量: {len(cached_wheels)}，先基于现有缓存做缺失校验")

        print("  正在验证离线依赖是否齐全...")
        max_auto_fix_rounds = 50
        for round_index in range(1, max_auto_fix_rounds + 1):
            validate_result = _run_offline_validation(pip_cache_dir)
            if validate_result.returncode == 0:
                print("  [OK] 离线依赖校验通过")
                break

            combined_output = (validate_result.stdout or "") + "\n" + (validate_result.stderr or "")
            missing_requirement = _extract_missing_requirement(combined_output)
            if not missing_requirement:
                print(combined_output)
                raise RuntimeError("无法自动识别缺失的离线依赖，请根据上面的 pip 输出手动排查")

            print(f"  [WARN] 检测到缺失依赖: {missing_requirement}")
            print(f"  正在自动补下第 {round_index} 个缺失项...")
            single_result = _run_pip_download([missing_requirement])
            if single_result.returncode != 0:
                if single_result.stdout:
                    print(single_result.stdout)
                if single_result.stderr:
                    print(single_result.stderr)
                raise RuntimeError(f"自动补下载失败: {missing_requirement}")
        else:
            raise RuntimeError("自动补齐离线依赖超过最大重试次数，请清理网络/磁盘问题后重试")

        removed_wheels = _prune_stale_wheels(pip_download_requirements)
        if removed_wheels:
            print(f"  [OK] 已清理历史残留 wheel {len(removed_wheels)} 个，避免 Docker 构建重复传输:")
            for file_name in removed_wheels:
                print(f"    - {file_name}")

        print("  正在生成精简版运行时 wheel 子集...")
        runtime_wheels = _rebuild_runtime_wheel_subset(
            pip_download_requirements,
            pip_cache_dir,
            pip_runtime_cache_dir,
        )
        print(f"  [OK] 运行时 wheel 子集已生成，数量: {len(runtime_wheels)}")

        print("  正在验证精简版 wheel 子集是否可离线安装...")
        runtime_validate_result = _run_offline_validation(pip_runtime_cache_dir)
        if runtime_validate_result.returncode != 0:
            combined_output = (runtime_validate_result.stdout or "") + "\n" + (runtime_validate_result.stderr or "")
            raise RuntimeError("精简版 wheel 子集校验失败:\n" + combined_output.strip())
        print("  [OK] 精简版 wheel 子集校验通过")

        print("  [OK] pip 包下载完成")
    except Exception as e:
        print(f"  [FAIL] pip 包下载失败: {e}")
        sys.exit(1)
    
    print()
    print("=" * 60)
    print("  [OK] 预下载完成!")
    print("=" * 60)
    
    print()
    print("缓存目录结构:")
    for root, dirs, files in os.walk(cache_dir):
        level = root.replace(cache_dir, '').count(os.sep)
        indent = ' ' * 2 * level
        print(f"{indent}{os.path.basename(root)}/")
        subindent = ' ' * 2 * (level + 1)
        for f in files:
            print(f"{subindent}{f}")
    
    print()
    print("现在可以运行: docker-compose build cross-encoder --no-cache")
    print()


if __name__ == "__main__":
    try:
        main()
    except Exception as e:
        print(f"\n发生错误: {e}")
        import traceback
        print(f"\n详细信息:\n{traceback.format_exc()}")
        sys.exit(1)
