import path from "node:path";
import { config as loadEnv } from "dotenv";

loadEnv({ path: path.resolve(process.cwd(), "../.env") });

// 静态导出供 Go 通过 go:embed 内嵌；开发模式保留 Next.js 的 API 代理。
const staticExport = process.env.IDEAOPS_STATIC_EXPORT === "1";

/** @type {import('next').NextConfig} */
const nextConfig = staticExport
  ? { output: "export" }
  : {
      output: "standalone",
      async rewrites() {
        const apiUrl = process.env.API_PROXY_URL || "http://localhost:8080";
        return [
          { source: "/api/:path*", destination: `${apiUrl}/api/:path*` },
          { source: "/uploads/:path*", destination: `${apiUrl}/uploads/:path*` },
        ];
      },
    };

export default nextConfig;
