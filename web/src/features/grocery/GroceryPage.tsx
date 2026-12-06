import { GroceryCard } from './GroceryCard';

/** The grocery list on its own page: the same card, given the whole screen. */
export function GroceryPage() {
  return (
    <div className="grocery-page">
      <GroceryCard />
    </div>
  );
}
