"use client";

import { useEffect, useState } from "react";

import { IdeaOpsDashboard } from "@/components/ideaops-dashboard";
import { LoadingScreen } from "@/components/ideaops-ui";
import { getSession } from "@/lib/session";

export default function AdminPage() {
  const [allowed, setAllowed] = useState<boolean | null>(null);

  useEffect(() => {
    const session = getSession();

    if (!session) {
      window.location.href = "/login";

      return;
    }
    if (session.user.role !== "admin") {
      window.location.href = "/";

      return;
    }
    setAllowed(true);
  }, []);

  if (allowed === null) return <LoadingScreen label="正在验证权限…" />;

  return allowed ? <IdeaOpsDashboard initialView="members" /> : null;
}
