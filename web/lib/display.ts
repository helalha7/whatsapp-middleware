import type { Conversation } from "./types";

const dateTime = new Intl.DateTimeFormat("en-GB", {
  dateStyle: "medium",
  timeStyle: "short",
  timeZone: "UTC",
});

export function formatTime(timestamp: string) {
  return dateTime.format(new Date(timestamp));
}

export function customerName(conversation: Conversation) {
  return conversation.customer_name.trim() || conversation.customer_wa_id;
}
