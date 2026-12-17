"use client";

import Link from "next/link";
import { useEffect } from "react";

import { BrandMark, Icon } from "@/components/ideaops-ui";

export default function Error({
  error,
  reset,
}: {
  error: Error;
  reset: () => void;
}) {
  useEffect(() => {
    // eslint-disable-next-line no-console
    console.error(error);
  }, [error]);

  return (
    <div className="app-loading">
      <BrandMark size="lg" />
      <strong>页面出了点问题</strong>
      <span>{error.message || "发生了未预期的错误。"}</span>
      <div className="loading-actions">
        <button className="btn btn-primary" type="button" onClick={reset}>
          <Icon name="refresh" size={15} />
          重试
        </button>
        <Link className="btn btn-ghost" href="/">
          返回工作区
        </Link>
      </div>
    </div>
  );
}
