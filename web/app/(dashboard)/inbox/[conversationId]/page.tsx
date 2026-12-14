import Link from "next/link";
import { notFound } from "next/navigation";
import { APIError } from "@/lib/api";
import { customerName } from "@/lib/display";
import { getConversation, getMessages, isConversationID } from "@/lib/inbox";
import { requireAccount } from "@/lib/session";
import { Transcript } from "./transcript";

export default async function ConversationPage({ params }: {
  params: Promise<{ conversationId: string }>;
}) {
  await requireAccount("tenant_owner");
  const { conversationId } = await params;
  if (!isConversationID(conversationId)) notFound();

  const [{ conversation }, page] = await Promise.all([
    getConversation(conversationId),
    getMessages(conversationId),
  ]).catch((error) => {
    if (error instanceof APIError && error.status === 404) notFound();
    throw error;
  });

  return (
    <>
      <div className="section-heading">
        <Link className="back-link" href="/inbox">← Back to inbox</Link>
        <h2 dir="auto">{customerName(conversation)}</h2>
        <p className="muted">WhatsApp ID: {conversation.customer_wa_id}</p>
      </div>
      <Transcript key={conversationId} conversationId={conversationId} initialPage={page} />
    </>
  );
}
