import type { ReactNode } from "react";
import { getInbox } from "@/lib/inbox";
import { requireAccount } from "@/lib/session";
import { ConversationList } from "./conversation-list";

export default async function InboxLayout({ children }: { children: ReactNode }) {
  await requireAccount("tenant_owner");
  const page = await getInbox();

  return (
    <div className="panel inbox">
      <ConversationList initialPage={page} />
      <section className="thread" aria-label="Conversation">{children}</section>
    </div>
  );
}
