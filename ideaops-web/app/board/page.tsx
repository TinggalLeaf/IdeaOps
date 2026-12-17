import { IdeaOpsDashboard } from "@/components/ideaops-dashboard";

export const metadata = {
  title: "项目看板",
};

export default function BoardPage() {
  return <IdeaOpsDashboard initialView="board" />;
}
