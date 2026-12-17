"use client";

import { FormEvent, useState } from "react";

import { BrandMark, Icon } from "@/components/ideaops-ui";
import { ThemeToggle } from "@/components/ideaops-shell";
import { api } from "@/lib/api";
import { setSession } from "@/lib/session";

const FEATURES = [
  {
    icon: "spark" as const,
    title: "AI 可行性分析",
    description: "每个想法自动获得评分、风险判断和下一步建议。",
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
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const login = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!email.trim() || !password.trim()) {
      setError("请输入邮箱和密码");

      return;
    }
    setLoading(true);
    setError("");
    try {
      const session = await api.login(email, password);

      setSession(session);
      window.location.href = "/";
    } catch (loginError) {
      setError(loginError instanceof Error ? loginError.message : "登录失败");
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
          <h2>欢迎回来</h2>
          <span>登录后继续管理你的项目想法。</span>
        </div>
        <form onSubmit={login}>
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
              autoComplete="current-password"
              type="password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
          </label>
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
            {loading ? "正在登录…" : "进入工作区"}
            <Icon name="arrow" size={16} />
          </button>
        </form>
        <div className="login-help">
          <Icon name="shield" size={16} />
          <p>
            使用管理员分配的账号登录。首个管理员由部署环境变量初始化，其他账号由管理员在成员管理中创建。
          </p>
        </div>
      </section>
    </main>
  );
}
