package kb

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	a "interview-agents/internal/contexts/kb/application"
	d "interview-agents/internal/contexts/kb/domain"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

var kbShares *a.KBShareService

var shareProxies []netip.Prefix

func InitKBShareHandler(s *a.KBShareService, proxies ...netip.Prefix) {
	kbShares = s
	shareProxies = proxies
}
func visitorIP(peer, forwarded string, proxies []netip.Prefix) (string, error) {
	addr, err := netip.ParseAddrPort(peer)
	if err != nil {
		return "", err
	}
	ip := addr.Addr().Unmap()
	// 从对端向前剥离已知代理。任意无效跳点都回退到已验证的连接对端。
	hops := strings.Split(forwarded, ",")
	for i := len(hops) - 1; i >= 0; i-- {
		if !slices.ContainsFunc(proxies, func(p netip.Prefix) bool { return p.Contains(ip) }) {
			break
		}
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return addr.Addr().Unmap().String(), nil
		}
		ip = hop.Unmap()
	}
	return ip.String(), nil
}
func writeShareResult(ctx context.Context, c *app.RequestContext, data any, err error) {
	c.Header("Cache-Control", "no-store")
	if err == nil {
		response.Success(ctx, c, data)
		return
	}
	status, code, message := 503, "service_unavailable", "分享服务暂不可用"
	for _, v := range []struct {
		err    error
		status int
		code   string
	}{
		{d.ErrShareNotFound, 404, "share_not_found"}, {a.ErrShareGone, 410, "share_gone"}, {a.ErrShareInput, 400, "invalid_request"}, {a.ErrSharePassword, 403, "share_password_invalid"}, {a.ErrShareLocked, 429, "share_password_locked"}, {a.ErrShareRate, 429, "rate_limited"}, {a.ErrShareLimit, 429, "share_daily_limit_exceeded"},
	} {
		if errors.Is(err, v.err) {
			status, code, message = v.status, v.code, v.err.Error()
			break
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		status, code, message = 504, "timeout", "分享问答超时"
	}
	c.JSON(status, map[string]string{"code": code, "message": message})
}
func ManageKBShares(ctx context.Context, c *app.RequestContext) {
	if kbShares == nil {
		response.Error(ctx, c, 503, "分享服务未就绪")
		return
	}
	kb, err := strconv.ParseUint(c.Param("kb_id"), 10, 64)
	if err != nil || kb == 0 {
		writeShareResult(ctx, c, nil, a.ErrShareInput)
		return
	}
	var data any
	switch string(c.Method()) {
	case "POST":
		var p a.CreateShareInput
		if len(c.Request.Body()) > 0 {
			if err := json.Unmarshal(c.Request.Body(), &p); err != nil {
				writeShareResult(ctx, c, nil, a.ErrShareInput)
				return
			}
		}
		p.KBID = kb
		data, err = kbShares.CreateShare(ctx, p)
	case "GET":
		data, err = kbShares.ListShares(ctx, kb)
	case "DELETE":
		id, e := strconv.ParseUint(c.Param("share_id"), 10, 64)
		if e != nil || id == 0 {
			writeShareResult(ctx, c, nil, a.ErrShareInput)
			return
		}
		err = kbShares.RevokeShare(ctx, kb, id)
	}
	writeShareResult(ctx, c, data, err)
}
func PublicKBShare(ctx context.Context, c *app.RequestContext) {
	if kbShares == nil {
		response.Error(ctx, c, 503, "分享服务未就绪")
		return
	}
	token := c.Param("token")
	if string(c.Method()) == "GET" {
		out, err := kbShares.GetPublicMeta(ctx, token)
		writeShareResult(ctx, c, out, err)
		return
	}
	var p struct {
		Query    string `json:"query"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(c.Request.Body(), &p); err != nil {
		writeShareResult(ctx, c, nil, a.ErrShareInput)
		return
	}
	ip, err := visitorIP(c.RemoteAddr().String(), string(c.GetHeader("X-Forwarded-For")), shareProxies)
	if err != nil {
		writeShareResult(ctx, c, nil, a.ErrShareInput)
		return
	}
	out, err := kbShares.AnswerPublicQuestion(ctx, a.PublicShareAskInput{Token: token, ClientIP: ip, Query: p.Query, Password: p.Password})
	writeShareResult(ctx, c, out, err)
}
