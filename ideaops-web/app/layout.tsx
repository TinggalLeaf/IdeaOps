import "@/styles/globals.css";
import type { Metadata, Viewport } from "next";

import { ThemeProvider } from "next-themes";

export const metadata: Metadata = {
  title: { default: "IdeaOps · 项目孵化与协作", template: "%s · IdeaOps" },
  description: "面向计算机专业小组的轻量级项目孵化与协作平台。",
  icons: { icon: "/favicon.ico" },
};

export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#f6f5f1" },
    { media: "(prefers-color-scheme: dark)", color: "#111418" },
  ],
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html suppressHydrationWarning lang="zh-CN">
      <body>
        <ThemeProvider
          disableTransitionOnChange
          enableSystem
          attribute="data-theme"
          defaultTheme="system"
          storageKey="ideaops-theme"
        >
          {children}
        </ThemeProvider>
      </body>
    </html>
  );
}
