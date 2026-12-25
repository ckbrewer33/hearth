import { createPortal } from 'react-dom';
import { Icon } from '../../components/Icon';
import { addDays, parseDate } from '../../lib/dates';
import { PinDialog } from '../auth/PinPad';
import { GroceryCard } from '../grocery/GroceryCard';
import { useMeals } from './useMeals';
import './meals.css';

/** The week's dinners beside the grocery list, like the paper planner on the fridge. Parents fill it in. */
export function MealsPage() {
  const meals = useMeals();
  const { monday, days, editing } = meals;

  return (
    <section className="meals-page">
      <div className="card meals-plan">
        <header className="meals-header">
          <div>
            <h1>Menu Plan</h1>
            <p>
              {shortDate(monday)} – {shortDate(addDays(monday, 6))}
            </p>
          </div>
          <Message meals={meals} />
          <button type="button" className="meals-button" aria-label="Previous week" disabled={meals.busy} onClick={() => meals.step(-1)}>
            <Icon name="chevronLeft" size={44} />
          </button>
          <button type="button" className="meals-button" aria-label="Next week" disabled={meals.busy} onClick={() => meals.step(1)}>
            <Icon name="chevronRight" size={44} />
          </button>
          <button type="button" className="meals-button" disabled={meals.busy || meals.isThisWeek} onClick={meals.goToThisWeek}>
            This week
          </button>
          <button
            type="button"
            className="meals-button meals-edit"
            disabled={meals.busy}
            onClick={editing ? meals.done : meals.edit}
          >
            {editing ? 'Done' : 'Edit'}
          </button>
        </header>

        {days.map((day) => (
          // A fieldset's legend sits in a gap in its border, the way the day does on paper.
          <fieldset key={day.date} className={`meals-day${day.date === meals.today ? ' is-today' : ''}${day.crossedOff ? ' is-crossed' : ''}`}>
            <legend>
              {weekday(day.date)} <small>{shortDate(day.date)}</small>
            </legend>
            {editing ? (
              <>
                <div className="meals-field">
                  <textarea
                    value={day.text}
                    className={day.text.split('\n').length > 3 ? 'is-long' : undefined}
                    // Not before it has loaded, or typing would replace a meal nobody saw.
                    disabled={!day.loaded}
                    onChange={(e) => meals.setText(day.date, e.target.value)}
                    onBlur={() => meals.saveDay(day.date)}
                    maxLength={200}
                    aria-label={`Dinner on ${weekday(day.date)}`}
                    placeholder="Dinner, then a line for each side dish"
                  />
                </div>
                {day.text.trim() !== '' && (
                  <button type="button" className="meals-button" onClick={() => meals.setCrossedOff(day.date, !day.crossedOff)}>
                    {day.crossedOff ? 'Un-cross' : 'Cross off'}
                  </button>
                )}
              </>
            ) : (
              day.text !== '' && <Dinner text={day.text} crossedOff={day.crossedOff} />
            )}
          </fieldset>
        ))}
      </div>

      <GroceryCard title="Shopping List" />

      {/* A portal draws its contents elsewhere in the page (Vue: <Teleport>). The wall's
          stage is scaled, and position: fixed doesn't escape that from inside. */}
      {meals.askingPin &&
        createPortal(
          <PinDialog title="Editing is for parents" hint="Enter your PIN." onSubmit={meals.tryPin} onCancel={meals.cancelPin} />,
          document.body,
        )}
    </section>
  );
}

function Dinner({ text, crossedOff }: { text: string; crossedOff: boolean }) {
  const [title, ...sides] = text.split('\n');
  // <s> is "no longer relevant"; the pen stroke through it is drawn in CSS.
  const Tag = crossedOff ? 's' : 'div';
  return (
    <Tag className="meals-dinner">
      <span className="meals-title">{title}</span>
      {sides.length > 0 && (
        <span className="meals-sides">
          {sides.map((side, i) => (
            <span key={i}>{side}</span>
          ))}
        </span>
      )}
    </Tag>
  );
}

/** One line about the plan as a whole: what's wrong, or how to start. */
function Message({ meals }: { meals: ReturnType<typeof useMeals> }) {
  const { problems, unsaved, editing, loadError, days } = meals;
  const [failed] = Object.keys(problems);
  let problem: string | null = null;
  if (editing && failed) problem = `${weekday(failed)} isn't saved: ${problems[failed]}`;
  else if (!editing && unsaved.length > 0) problem = `${weekday(unsaved[0])} has changes that aren't saved. Tap Edit to finish.`;
  else if (loadError) problem = loadError;

  if (problem) {
    return (
      <p className="meals-message card-error" role="alert">
        {problem}
      </p>
    );
  }
  const empty = !editing && days.every((day) => day.loaded && day.text === '');
  return <p className="meals-message card-empty">{empty && 'Nothing planned yet. Tap Edit to fill in the week.'}</p>;
}

const weekday = (date: string) => parseDate(date).toLocaleDateString([], { weekday: 'long' });
const shortDate = (date: string) => parseDate(date).toLocaleDateString([], { month: 'short', day: 'numeric' });
