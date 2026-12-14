"use server";

import { APIError } from "@/lib/api";
import { getInbox, getMessages, isConversationID } from "@/lib/inbox";

export async function loadConversations(cursor: string) {
  if (typeof cursor !== "string" || !cursor || cursor.length > 128) {
    return { error: "Refresh the inbox and try again." };
  }

  try {
    return { page: await getInbox(cursor) };
  } catch (error) {
    if (error instanceof APIError) return { error: "Could not load more conversations. Try again." };
    throw error;
  }
}

export async function loadOlderMessages(id: string, cursor: string) {
  if (typeof id !== "string" || !isConversationID(id) ||
      typeof cursor !== "string" || !cursor || cursor.length > 128) {
    return { error: "Refresh the conversation and try again." };
  }

  try {
    return { page: await getMessages(id, cursor) };
  } catch (error) {
    if (error instanceof APIError) {
      return { error: error.status === 404
        ? "This conversation is no longer available."
        : "Could not load older messages. Try again." };
    }
    throw error;
  }
}
