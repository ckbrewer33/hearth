/** The big number: "12 days", or "Today!" and "Tomorrow" in words. */
export function Days({ daysLeft }: { daysLeft: number }) {
  if (daysLeft <= 1) {
    return (
      <span className="countdown-days">
        <strong className="countdown-days-word">{daysLeft === 0 ? 'Today!' : 'Tomorrow'}</strong>
      </span>
    );
  }
  return (
    <span className="countdown-days">
      <strong>{daysLeft}</strong>
      <span>days</span>
    </span>
  );
}
