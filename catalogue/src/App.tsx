import { ArticlePage } from './ArticlePage';
import { firm } from './firm';
import { List } from './List';
import { Link, listPath, useRoute } from './route';

export function App() {
  const route = useRoute();
  return (
    <>
      <header className="top">
        <Link className="brand" href={listPath('')}>
          {firm.name} <span>Reservdelar</span>
        </Link>
        <a href={firm.phoneLink}>{firm.phone}</a>
      </header>
      {/* The list stays underneath, so that going back shows it as it was. */}
      <div hidden={route.article !== undefined}>
        <List active={route.article === undefined} initialQuery={route.query} />
      </div>
      {route.article !== undefined && <ArticlePage key={route.article} id={route.article} />}
      <footer>
        <p>Priserna är inklusive moms. Du betalar hos oss, inte här på sidan.</p>
        <p>
          <a href={firm.phoneLink}>{firm.phone}</a> <a href={`mailto:${firm.email}`}>{firm.email}</a>{' '}
          <a href={firm.website}>www.stallarholmensmarin.se</a>
        </p>
      </footer>
    </>
  );
}
