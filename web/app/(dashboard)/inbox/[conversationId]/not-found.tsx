import Link from "next/link";

export default function ConversationNotFound() {
  return (
    <div className="empty thread-placeholder">
      <h2>Conversation not found</h2>
      <Link href="/inbox">Back to inbox</Link>
    </div>
  );
}
