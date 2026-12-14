import "server-only";

import { sessionJSON } from "./session";
import type { Conversation, InboxPage, MessagePage } from "./types";

const inboxPath = "/v1/tenants/me/conversations";

export function isConversationID(value: string) {
  return /^[1-9][0-9]{0,18}$/.test(value);
}

export function getInbox(cursor?: string) {
  return sessionJSON<InboxPage>(withCursor(inboxPath, cursor));
}

export function getConversation(id: string) {
  return sessionJSON<{ conversation: Conversation }>(`${inboxPath}/${id}`);
}

export function getMessages(id: string, cursor?: string) {
  return sessionJSON<MessagePage>(withCursor(`${inboxPath}/${id}/messages`, cursor));
}

function withCursor(path: string, cursor?: string) {
  return cursor ? `${path}?${new URLSearchParams({ cursor })}` : path;
}
