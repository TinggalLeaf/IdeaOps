import { IdeaOpsDashboard } from "@/components/ideaops-dashboard";

export const metadata = {
  title: "团队空间",
};

export default function TeamsPage() {
  return <IdeaOpsDashboard initialView="teams" />;
}
