"use client";

import { useState, useTransition } from "react";
import { loadOlderMessages } from "@/app/actions/inbox";
import { formatTime } from "@/lib/display";
import type { MessagePage } from "@/lib/types";

export function Transcript({ conversationId, initialPage }: {
  conversationId: string;
  initialPage: MessagePage;
}) {
  const [messages, setMessages] = useState(initialPage.messages);
  const [cursor, setCursor] = useState(initialPage.next_cursor);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();

  function loadOlder() {
    if (!cursor || pending) return;
    setError("");
    startTransition(async () => {
      const result = await loadOlderMessages(conversationId, cursor);
      if (result.page) {
        const page = result.page;
        setMessages((current) => [...page.messages, ...current]);
        setCursor(page.next_cursor);
      } else {
        setError(result.error);
      }
    });
  }

  return (
    <div className="transcript">
      {cursor && (
        <div className="older">
          <button type="button" className="secondary" disabled={pending} onClick={loadOlder}>
            {pending ? "Loading…" : "Load older messages"}
          </button>
          {error && <p role="alert" className="error-text">{error}</p>}
        </div>
      )}
      {messages.length === 0 && <p className="muted">This conversation has no messages yet.</p>}
      <ol aria-label="Messages">
        {messages.map((message) => (
          <li key={message.id} className={`message ${message.direction}`}>
            <div className="message-meta">
              <strong>{message.direction === "inbound" ? "Customer" : "Assistant"}</strong>
              <time dateTime={message.created_at}>{formatTime(message.created_at)} UTC</time>
            </div>
            <p dir="auto">{message.content}</p>
          </li>
        ))}
      </ol>
    </div>
  );
}
