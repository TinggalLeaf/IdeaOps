"use client";

import { FormEvent, useState } from "react";

import { BrandMark, Icon } from "@/components/ideaops-ui";
import { ThemeToggle } from "@/components/ideaops-shell";
import { APIError, api } from "@/lib/api";
import { setSession } from "@/lib/session";

const FEATURES = [
  {
    icon: "spark" as const,
    title: "AI 可行性分析",
    description: "手动运行或明确 @AI，获取工程判断、风险与验证步骤。",
  },
  {
    icon: "file" as const,
    title: "增量项目文档",
    description: "根据讨论持续重写文档，每次决策都有版本可查。",
  },
  {
    icon: "grid" as const,
    title: "数据大屏",
    description: "项目健康度、孵化流水线与团队动态一屏掌握。",
  },
];

export default function LoginPage() {
  const [mode, setMode] = useState<"login" | "register">("login");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [captcha, setCaptcha] = useState<{
    captchaId: string;
    image: string;
  } | null>(null);
  const [captchaValue, setCaptchaValue] = useState("");

  const refreshCaptcha = async () => {
    setCaptchaValue("");
    setCaptcha(await api.getCaptcha());
  };

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (
      !email.trim() ||
      !password.trim() ||
      (mode === "register" && !name.trim()) ||
      (mode === "login" && captcha && !captchaValue.trim())
    ) {
      setError("请完整填写账号信息");

      return;
    }
    if (mode === "register" && password !== confirmation) {
      setError("两次输入的密码不一致");

      return;
    }
    setLoading(true);
    setError("");
    try {
      const session =
        mode === "login"
          ? await api.login(email, password, captcha?.captchaId, captchaValue)
          : await api.register(name, email, password);

      setCaptcha(null);
      setCaptchaValue("");
      setSession(session);
      window.location.href = "/";
    } catch (submitError) {
      setError(
        submitError instanceof Error ? submitError.message : "操作失败",
      );
      // 登录失败后：服务端可能要求下一次输入验证码；已展示的验证码均为一次性，需要换一张
      if (mode === "login") {
        if (
          submitError instanceof APIError &&
          submitError.payload?.captchaRequired === true
        ) {
          void refreshCaptcha().catch(() => undefined);
        } else if (captcha) {
          void refreshCaptcha().catch(() => undefined);
        }
      }
      setLoading(false);
    }
  };

  return (
    <main className="login-page">
      <div className="login-theme">
        <ThemeToggle />
      </div>
      <section className="login-showcase">
        <div className="login-brand">
          <BrandMark />
          <strong>IdeaOps</strong>
          <span>项目孵化指挥舱</span>
        </div>
        <div className="login-pitch">
          <h1>把零散想法，变成可验证、可协作的项目。</h1>
          <p>面向计算机专业小组的轻量级项目孵化与协作平台。</p>
          <ul>
            {FEATURES.map((feature) => (
              <li key={feature.title}>
                <span className="feature-icon">
                  <Icon name={feature.icon} size={17} />
                </span>
                <div>
                  <strong>{feature.title}</strong>
                  <span>{feature.description}</span>
                </div>
              </li>
            ))}
          </ul>
        </div>
        <p className="login-foot">计算机小组 · 私有工作区</p>
      </section>

      <section className="login-card">
        <div className="login-head">
          <h2>{mode === "login" ? "欢迎回来" : "创建你的账号"}</h2>
          <span>
            {mode === "login"
              ? "登录后继续管理你的团队项目。"
              : "注册后加入游客分组，可创建自己的团队。"}
          </span>
        </div>
        <div aria-label="登录或注册" className="login-mode-switch" role="group">
          <button
            aria-pressed={mode === "login"}
            className={mode === "login" ? "active" : ""}
            type="button"
            onClick={() => {
              setMode("login");
              setError("");
            }}
          >
            登录
          </button>
          <button
            aria-pressed={mode === "register"}
            className={mode === "register" ? "active" : ""}
            type="button"
            onClick={() => {
              setMode("register");
              setError("");
            }}
          >
            注册
          </button>
        </div>
        <form onSubmit={submit}>
          {mode === "register" ? (
            <label className="field">
              <span>姓名</span>
              <input
                required
                autoComplete="name"
                maxLength={40}
                value={name}
                onChange={(event) => setName(event.target.value)}
              />
            </label>
          ) : null}
          <label className="field">
            <span>邮箱</span>
            <input
              autoComplete="email"
              type="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
            />
          </label>
          <label className="field">
            <span>密码</span>
            <input
              autoComplete={
                mode === "login" ? "current-password" : "new-password"
              }
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
          </label>
          {mode === "register" ? (
            <label className="field">
              <span>确认密码</span>
              <input
                required
                autoComplete="new-password"
                minLength={8}
                type="password"
                value={confirmation}
                onChange={(event) => setConfirmation(event.target.value)}
              />
            </label>
          ) : null}
          {mode === "login" && captcha ? (
            <div className="field">
              <span>图形验证码</span>
              <div className="captcha-input">
                <input
                  autoComplete="off"
                  placeholder="输入图中字符"
                  value={captchaValue}
                  onChange={(event) => setCaptchaValue(event.target.value)}
                />
                <button
                  aria-label="刷新验证码"
                  className="captcha-image"
                  title="看不清？点击换一张"
                  type="button"
                  onClick={() => void refreshCaptcha()}
                >
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img alt="图形验证码" src={captcha.image} />
                </button>
              </div>
              <small>点击图片可换一张；区分大小写，已剔除 0/o、1/l 等易混淆字符。</small>
            </div>
          ) : null}
          {error ? (
            <p className="field-error" role="alert">
              <Icon name="alert" size={14} />
              {error}
            </p>
          ) : null}
          <button
            className="btn btn-primary login-submit"
            disabled={loading}
            type="submit"
          >
            {loading
              ? "正在处理…"
              : mode === "login"
                ? "进入工作区"
                : "注册并创建团队"}
            <Icon name="arrow" size={16} />
          </button>
        </form>
        <div className="login-help">
          <Icon name="shield" size={16} />
          <p>
            {mode === "login"
              ? "首个管理员由部署环境变量初始化。团队负责人可添加已注册用户，管理员可全局分配。"
              : "注册后默认属于游客分组，看不到现有团队内容；可创建一个或多个团队，也可等待管理员分配。"}
          </p>
        </div>
      </section>
    </main>
  );
}
