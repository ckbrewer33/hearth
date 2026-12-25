/** The big check under someone's finished list. It plays once as it appears, then stays; chores.css has the motion. */
export function AllDone({ name }: { name: string }) {
  return (
    <div className="all-done">
      <div className="all-done-badge" aria-hidden="true">
        <svg viewBox="0 0 24 24">
          {/* pathLength makes the line count as 1 long, so the CSS can draw it without knowing its real length. */}
          <path d="M6.5 12.5l4 4L17.5 8.5" pathLength={1} />
        </svg>
      </div>
      <p>All done, {name}!</p>
    </div>
  );
}
