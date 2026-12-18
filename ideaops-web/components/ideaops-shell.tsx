"use client";

import type { Notification, User } from "./ideaops-types";

import * as React from "react";
import { useTheme } from "next-themes";

import { Avatar, BrandMark, Icon, type IconName } from "./ideaops-ui";

export type View =
  | "overview"
  | "board"
  | "teams"
  | "admin"
  | "documents"
  | "members"
  | "logs"
  | "integrations";

export const NAV_ITEMS: {
  id: View;
  label: string;
  icon: IconName;
  admin?: boolean;
}[] = [
  { id: "overview", label: "总览大屏", icon: "grid" },
  { id: "board", label: "项目看板", icon: "board" },
  { id: "teams", label: "团队空间", icon: "users" },
  { id: "documents", label: "文档中心", icon: "file" },
  { id: "admin", label: "管理中心", icon: "shield", admin: true },
];

const NOTIFICATION_ICON: Record<string, IconName> = {
  comment: "message",
  document: "file",
  status: "arrow",
  mention: "users",
};

function useNow() {
  const [now, setNow] = React.useState(() => new Date());

  React.useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 1000);

    return () => window.clearInterval(timer);
  }, []);

  return now;
}

function useOutsideClose(
  ref: React.RefObject<HTMLElement | null>,
  onClose: () => void,
  active: boolean,
) {
  React.useEffect(() => {
    if (!active) return;
    const onPointer = (event: MouseEvent) => {
      if (ref.current && !ref.current.contains(event.target as Node)) onClose();
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };

    document.addEventListener("mousedown", onPointer);
    document.addEventListener("keydown", onKey);

    return () => {
      document.removeEventListener("mousedown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [active, onClose, ref]);
}

export function ThemeToggle() {
  const { resolvedTheme, setTheme } = useTheme();
  const [mounted, setMounted] = React.useState(false);

  React.useEffect(() => setMounted(true), []);
  const dark = mounted && resolvedTheme === "dark";
  const label = dark ? "切换到浅色主题" : "切换到深色主题";

  return (
    <button
      aria-label={label}
      className="icon-btn theme-toggle"
      title={mounted ? label : "切换明暗主题"}
      type="button"
      onClick={() => setTheme(dark ? "light" : "dark")}
    >
      <Icon name={dark ? "sun" : "moon"} size={17} />
    </button>
  );
}

function FullscreenToggle() {
  const [isFullscreen, setFullscreen] = React.useState(false);

  React.useEffect(() => {
    const onChange = () => setFullscreen(Boolean(document.fullscreenElement));

    document.addEventListener("fullscreenchange", onChange);

    return () => document.removeEventListener("fullscreenchange", onChange);
  }, []);
  const toggle = () => {
    if (document.fullscreenElement) {
      void document.exitFullscreen();

      return;
    }
    void document.documentElement.requestFullscreen().catch(() => undefined);
  };

  return (
    <button
      aria-label={isFullscreen ? "退出全屏" : "进入全屏大屏模式"}
      className="icon-btn fullscreen-toggle"
      title={isFullscreen ? "退出全屏" : "全屏大屏模式"}
      type="button"
      onClick={toggle}
    >
      <Icon name={isFullscreen ? "minimize" : "maximize"} size={17} />
    </button>
  );
}

export function AppShell({
  view,
  onNavigate,
  isAdmin,
  user,
  workspaceName,
  workspaceDescription,
  query,
  onQuery,
  searchRef,
  notifications,
  onMarkRead,
  onSelectProject,
  lastSynced,
  onLogout,
  onChangePassword,
  children,
}: {
  view: View;
  onNavigate: (view: View) => void;
  isAdmin: boolean;
  user: User;
  workspaceName: string;
  workspaceDescription: string;
  query: string;
  onQuery: (value: string) => void;
  searchRef: React.RefObject<HTMLInputElement | null>;
  notifications: Notification[];
  onMarkRead: () => void;
  onSelectProject: (id: string) => void;
  lastSynced: Date | null;
  onLogout: () => void;
  onChangePassword: () => void;
  children: React.ReactNode;
}) {
  const now = useNow();
  const [menuOpen, setMenuOpen] = React.useState(false);
  const [notifOpen, setNotifOpen] = React.useState(false);
  const [userOpen, setUserOpen] = React.useState(false);
  const notifRef = React.useRef<HTMLDivElement>(null);
  const userRef = React.useRef<HTMLDivElement>(null);
  const closeNotif = React.useCallback(() => setNotifOpen(false), []);
  const closeUser = React.useCallback(() => setUserOpen(false), []);

  useOutsideClose(notifRef, closeNotif, notifOpen);
  useOutsideClose(userRef, closeUser, userOpen);

  const unread = notifications.filter(
    (notification) => !notification.read,
  ).length;
  const items = NAV_ITEMS.filter((item) => !item.admin || isAdmin);
  const syncAge = lastSynced
    ? Math.max(0, Math.round((now.getTime() - lastSynced.getTime()) / 1000))
    : null;
  const syncLabel =
    syncAge === null
      ? "连接中"
      : syncAge < 10
        ? "实时同步"
        : `${syncAge} 秒前同步`;

  const go = (next: View) => {
    onNavigate(next);
    setMenuOpen(false);
  };

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="topbar-left">
          <button
            aria-expanded={menuOpen}
            aria-label={menuOpen ? "收起导航" : "展开导航"}
            className="icon-btn mobile-menu-btn"
            type="button"
            onClick={() => setMenuOpen((open) => !open)}
          >
            <Icon name={menuOpen ? "close" : "menu"} />
          </button>
          <div className="brand">
            <BrandMark />
            <div>
              <strong>{workspaceName}</strong>
              <span>{workspaceDescription}</span>
            </div>
          </div>
        </div>

        <nav
          aria-label="主导航"
          className={menuOpen ? "top-nav open" : "top-nav"}
        >
          {items.map((item) => (
            <button
              key={item.id}
              aria-current={view === item.id ? "page" : undefined}
              className={view === item.id ? "nav-item active" : "nav-item"}
              type="button"
              onClick={() => go(item.id)}
            >
              <Icon name={item.icon} size={16} />
              <span>{item.label}</span>
            </button>
          ))}
        </nav>

        <div className="topbar-right">
          <label className="search">
            <Icon name="search" size={16} />
            <input
              ref={searchRef}
              aria-label="搜索项目、标签"
              placeholder="搜索项目、标签…"
              value={query}
              onChange={(event) => onQuery(event.target.value)}
            />
            <kbd>⌘K</kbd>
          </label>

          <div aria-hidden="true" className="live-clock">
            <strong>
              {now.toLocaleTimeString("zh-CN", { hour12: false })}
            </strong>
            <span>
              {now.toLocaleDateString("zh-CN", {
                month: "long",
                day: "numeric",
                weekday: "long",
              })}
            </span>
          </div>

          <span
            className="sync-pill"
            title={
              lastSynced
                ? `最近同步 ${lastSynced.toLocaleTimeString("zh-CN", { hour12: false })}`
                : "正在连接服务"
            }
          >
            <i />
            {syncLabel}
          </span>

          <ThemeToggle />
          <FullscreenToggle />

          <div ref={notifRef} className="popover-wrap">
            <button
              aria-expanded={notifOpen}
              aria-label={unread > 0 ? `通知，${unread} 条未读` : "通知"}
              className="icon-btn notif-btn"
              type="button"
              onClick={() => {
                setUserOpen(false);
                setNotifOpen((open) => !open);
              }}
            >
              <Icon name="bell" size={18} />
              {unread > 0 ? (
                <span className="notif-badge">{unread}</span>
              ) : null}
            </button>
            {notifOpen ? (
              <div className="popover notif-popover">
                <div className="popover-head">
                  <strong>通知</strong>
                  <button
                    className="link-button"
                    disabled={unread === 0}
                    type="button"
                    onClick={onMarkRead}
                  >
                    全部已读
                  </button>
                </div>
                {notifications.length === 0 ? (
                  <p className="chart-empty">暂无通知</p>
                ) : (
                  <ul className="feed-list">
                    {notifications.slice(0, 8).map((notification) => (
                      <li
                        key={notification.id}
                        className={
                          notification.read ? "feed-item" : "feed-item unread"
                        }
                      >
                        <span className={`feed-icon feed-${notification.type}`}>
                          <Icon
                            name={
                              NOTIFICATION_ICON[notification.type] ?? "bell"
                            }
                            size={15}
                          />
                        </span>
                        {notification.projectId ? (
                          <button
                            className="notification-content"
                            type="button"
                            onClick={() => {
                              setNotifOpen(false);
                              onSelectProject(notification.projectId!);
                            }}
                          >
                            <strong>{notification.title}</strong>
                            <span>{notification.detail}</span>
                            <small>{notification.time}</small>
                          </button>
                        ) : (
                          <div>
                            <strong>{notification.title}</strong>
                            <span>{notification.detail}</span>
                            <small>{notification.time}</small>
                          </div>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            ) : null}
          </div>

          <div ref={userRef} className="popover-wrap">
            <button
              aria-expanded={userOpen}
              aria-label="账户菜单"
              className="user-trigger"
              type="button"
              onClick={() => {
                setNotifOpen(false);
                setUserOpen((open) => !open);
              }}
            >
              <Avatar initials={user.initials} name={user.name} />
            </button>
            {userOpen ? (
              <div className="popover user-popover">
                <div className="user-card">
                  <Avatar initials={user.initials} name={user.name} size="lg" />
                  <div>
                    <strong>{user.name}</strong>
                    <span>{user.email}</span>
                    <em>
                      {isAdmin
                        ? "管理员"
                        : user.role === "guest"
                          ? "游客"
                          : "注册用户"}
                    </em>
                  </div>
                </div>
                <button
                  className="popover-item"
                  type="button"
                  onClick={() => {
                    setUserOpen(false);
                    onChangePassword();
                  }}
                >
                  <Icon name="key" size={16} />
                  修改密码
                </button>
                <button
                  className="popover-item"
                  type="button"
                  onClick={() => {
                    setUserOpen(false);
                    onLogout();
                  }}
                >
                  <Icon name="logout" size={16} />
                  退出登录
                </button>
              </div>
            ) : null}
          </div>
        </div>
      </header>

      <main className="main-area">{children}</main>
    </div>
  );
}
