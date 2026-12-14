export type Role = "tenant_owner" | "platform_admin";

export type Account = {
  username: string;
  role: Role;
  tenant_id: number | null;
};

export type Conversation = {
  id: number;
  customer_wa_id: string;
  customer_name: string;
  last_message_at: string | null;
  created_at: string;
};

export type ConversationSummary = Conversation & {
  last_message_preview: string | null;
};

export type InboxPage = {
  conversations: ConversationSummary[];
  next_cursor: string | null;
};

export type Message = {
  id: number;
  direction: "inbound" | "outbound";
  content: string;
  created_at: string;
  chat_session_id?: number;
};

export type MessagePage = {
  messages: Message[];
  next_cursor: string | null;
};

export type TenantPage = {
  tenants: {
    id: number;
    name: string;
    waba_id: string;
    display_phone_number: string;
  }[];
  metadata: { current_page?: number; last_page?: number; total_records?: number };
};
