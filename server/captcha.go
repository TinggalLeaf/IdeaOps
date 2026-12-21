package main

import (
	"image/color"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mojocn/base64Captcha"
)

// 验证码内存存储：上限 1 万个，10 分钟过期。
var captchaStore = base64Captcha.NewMemoryStore(10000, 10*time.Minute)

func atoiClamp(value string, fallback, lo, hi int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return max(lo, min(hi, parsed))
}

func (s *Server) captchaEnabled() bool {
	return s.setting("captcha_enabled") == "1"
}

// captchaDriver 按工作区设置生成验证码驱动：字符集去掉易混淆的 0/o/1/l/i。
func (s *Server) captchaDriver() *base64Captcha.DriverString {
	length := atoiClamp(s.setting("captcha_length"), 4, 4, 8)
	width := atoiClamp(s.setting("captcha_width"), 240, 200, 400)
	height := atoiClamp(s.setting("captcha_height"), 80, 60, 120)
	noise := atoiClamp(s.setting("captcha_noise"), 30, 0, 200)
	lines := atoiClamp(s.setting("captcha_lines"), 14, 0, 14)
	bg := &color.RGBA{R: 255, G: 255, B: 255, A: 255}
	return base64Captcha.NewDriverString(height, width, noise, lines, length, "23456789abcdefghjkmnpqrstuvwxyz", bg, nil, nil)
}

// serveCaptcha 签发新的图形验证码，无需登录。
func (s *Server) serveCaptcha(w http.ResponseWriter, _ *http.Request) {
	captcha := base64Captcha.NewCaptcha(s.captchaDriver(), captchaStore)
	id, image, _, err := captcha.Generate()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "验证码生成失败，请稍后重试")
		return
	}
	if !strings.HasPrefix(image, "data:image/") {
		image = "data:image/png;base64," + image
	}
	writeJSON(w, http.StatusOK, map[string]string{"captchaId": id, "image": image})
}

// captchaRequiredFor 登录失败一次后再次尝试即要求验证码（可在工作区设置中关闭）。
func (s *Server) captchaRequiredFor(email string) bool {
	return s.captchaEnabled() && s.loginGuard.hasFailures(email)
}

// verifyCaptcha 校验并销毁一次性验证码。
func (s *Server) verifyCaptcha(id, value string) bool {
	id = strings.TrimSpace(id)
	value = strings.TrimSpace(value)
	if id == "" || value == "" {
		return false
	}
	return captchaStore.Verify(id, value, true)
}
