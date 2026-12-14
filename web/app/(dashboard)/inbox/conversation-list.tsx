"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useState, useTransition } from "react";
import { loadConversations } from "@/app/actions/inbox";
import { customerName, formatTime } from "@/lib/display";
import type { InboxPage } from "@/lib/types";

export function ConversationList({ initialPage }: { initialPage: InboxPage }) {
  const { conversationId } = useParams<{ conversationId?: string }>();
  const [conversations, setConversations] = useState(initialPage.conversations);
  const [cursor, setCursor] = useState(initialPage.next_cursor);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();

  function loadMore() {
    if (!cursor || pending) return;
    setError("");
    startTransition(async () => {
      const result = await loadConversations(cursor);
      if (result.page) {
        const page = result.page;
        setConversations((current) => {
          const seen = new Set(current.map((conversation) => conversation.id));
          return [...current, ...page.conversations.filter((conversation) => !seen.has(conversation.id))];
        });
        setCursor(page.next_cursor);
      } else {
        setError(result.error);
      }
    });
  }

  return (
    <aside className="conversation-list" data-chat-open={!!conversationId}>
      <div className="section-heading">
        <h1>Inbox</h1>
        <p className="muted">Your customer conversations</p>
      </div>
      {conversations.length === 0 && <p className="list-note muted">No conversations yet.</p>}
      <nav aria-label="Conversations">
        <ul>
          {conversations.map((conversation) => {
            const id = String(conversation.id);
            const timestamp = conversation.last_message_at ?? conversation.created_at;
            return (
              <li key={id}>
                <Link href={`/inbox/${id}`} aria-current={conversationId === id ? "page" : undefined}>
                  <strong dir="auto">{customerName(conversation)}</strong>
                  <span dir="auto" className="preview">{conversation.last_message_preview || "No messages yet"}</span>
                  <time dateTime={timestamp}>{formatTime(timestamp)} UTC</time>
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>
      {cursor && (
        <div className="list-note">
          {error && <p role="alert" className="error-text">{error}</p>}
          <button type="button" className="secondary" disabled={pending} onClick={loadMore}>
            {pending ? "Loading…" : "Load more conversations"}
          </button>
        </div>
      )}
    </aside>
  );
}
