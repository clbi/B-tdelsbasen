import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { explain, get, type Article } from './api';
import { ArticlePanel } from './ArticlePanel';
import { ExportButton } from './Export';
import { formatPrice } from './format';
import { go, goInstead, useRoute } from './route';
import { Help, TipButton } from './Tip';
import { ErrorText, hasMouse } from './ui';

const PAGE_SIZE = 50;

/** The long hint in the search field is cut off on a phone. */
const narrow = matchMedia('(max-width: 860px)').matches;

/** The names the API sorts by, with the headings of the columns. */
const COLUMNS = { number: 'Artikelnr', name: 'Benämning', brand: 'Märke', quantity: 'I lager', price: 'Pris', web: 'Webben' };
type Column = keyof typeof COLUMNS;
type Sort = { column: Column; descending: boolean };

/** A heading that sorts by its column. A second press turns the order around. */
function SortHeading({ column, sort, onSort, className, children }: {
  column: Column;
  sort: Sort | undefined;
  onSort: (sort: Sort) => void;
  className?: string;
  children?: ReactNode;
}) {
  const current = sort?.column === column ? sort : undefined;
  return (
    <th className={className} aria-sort={current && (current.descending ? 'descending' : 'ascending')}>
      <button type="button" className="sort" onClick={() => onSort({ column, descending: !!current && !current.descending })}>
        {COLUMNS[column]}<span className="arrow" aria-hidden="true">{current && (current.descending ? '▼' : '▲')}</span>
      </button>
      {children}
    </th>
  );
}

export function Articles() {
  const [query, setQuery] = useState('');
  const [articles, setArticles] = useState<Article[]>();
  const [more, setMore] = useState(false);
  const [deleted, setDeleted] = useState(false);
  /** Undefined shows the list the way it starts, which for deleted articles is the latest first. */
  const [sort, setSort] = useState<Sort>();
  const [error, setError] = useState('');
  const [, id] = useRoute();
  const selected = id === 'new' ? id : Number(id) || undefined;
  const latest = useRef<AbortController>(undefined);

  /** Loads the first count matches. A newer search replaces one that is still running. */
  const load = useCallback(async (count: number) => {
    latest.current?.abort();
    const controller = new AbortController();
    latest.current = controller;
    const found: Article[] = [];
    try {
      while (found.length < count) {
        const params = new URLSearchParams({ q: query, limit: String(PAGE_SIZE), offset: String(found.length) });
        if (sort) params.set('sort', (sort.descending ? '-' : '') + sort.column);
        const page = await get<Article[]>(`/api/${deleted ? 'deleted-articles' : 'articles'}?${params}`, controller.signal);
        found.push(...page);
        if (page.length < PAGE_SIZE) break;
      }
      setArticles(found);
      setMore(found.length === count);
      setError('');
    } catch (err) {
      if (!controller.signal.aborted) setError(explain(err));
    }
  }, [query, deleted, sort]);

  useEffect(() => {
    const timer = setTimeout(() => void load(PAGE_SIZE), 200);
    return () => clearTimeout(timer);
  }, [load]);

  // The register starts in article number order, so its heading says so.
  const shownSort = sort ?? (deleted ? undefined : { column: 'number' as const, descending: false });

  const reload = () => load(Math.max(PAGE_SIZE, Math.ceil((articles?.length ?? 0) / PAGE_SIZE) * PAGE_SIZE));

  function show(nextDeleted: boolean) {
    setArticles(undefined); // the other list must not be taken for this one
    setMore(false);
    setQuery('');
    setSort(undefined);
    setDeleted(nextDeleted);
    go('articles');
  }

  return (
    <div className="split">
      <main className="list">
        <div className="toolbar">
          <input
            type="search"
            aria-label="Sök artikel"
            placeholder={narrow ? 'Sök nummer, namn eller märke' : 'Sök på nummer, benämning, märke eller vad den passar till'}
            value={query}
            autoFocus={hasMouse}
            onChange={(e) => setQuery(e.target.value)}
          />
          <TipButton tip="Lägg upp en del som inte finns i registret." className="button" onClick={() => go('articles/new')}>Ny artikel</TipButton>
          <ExportButton />
        </div>
        <ErrorText>{error}</ErrorText>
        {deleted && (
          <div className="notice">
            <p><strong>Borttagna artiklar.</strong> De syns inte i registret eller på webben. Välj en artikel för att lägga tillbaka den.</p>
            <div className="actions"><button type="button" className="button quiet" onClick={() => show(false)}>Tillbaka till registret</button></div>
          </div>
        )}
        {deleted && articles?.length === 0 && !query.trim() && <p className="empty">Inga artiklar är borttagna.</p>}
        {articles?.length === 0 && (!deleted || query.trim()) && (
          query.trim() ? (
            <div className="empty">
              <p>Ingen artikel matchar sökningen. Prova färre ord eller bara en del av numret.</p>
              <button type="button" className="button quiet" onClick={() => setQuery('')}>Rensa sökningen</button>
            </div>
          ) : (
            <div className="empty">
              <p>Registret är tomt. Så här kommer du igång:</p>
              <ol>
                <li>Lägg upp hyllor och lådor under Lagerplatser.</li>
                <li>Tryck på Ny artikel här och fyll i nummer och benämning.</li>
                <li>Tryck på Lägg till på artikeln och skriv hur många som ligger på hyllan.</li>
              </ol>
              <p>Har du redan en lista i Excel kan du läsa in den i stället.</p>
              <button type="button" className="button quiet" onClick={() => go('import')}>Importera från Excel</button>
            </div>
          )
        )}
        {!!articles?.length && !deleted && <p className="list-hint">Välj en artikel för att se var den ligger och för att ändra antalet.<span className="wide-only"> Tryck på en rubrik för att sortera.</span></p>}
        {!!articles?.length && (
          <div className="sort-by">
            <label htmlFor="sort-by">Sortera på</label>
            <select
              id="sort-by"
              value={shownSort?.column ?? ''}
              onChange={(e) => setSort({ column: e.target.value as Column, descending: false })}
            >
              {!shownSort && <option value="">Senast borttagen</option>}
              {Object.entries(COLUMNS).map(([column, heading]) => <option key={column} value={column}>{heading}</option>)}
            </select>
            {shownSort && (
              <button type="button" className="button quiet" onClick={() => setSort({ ...shownSort, descending: !shownSort.descending })}>
                {shownSort.descending ? '▼ Fallande' : '▲ Stigande'}
              </button>
            )}
          </div>
        )}
        {!!articles?.length && (
          <table className="cards articles">
            <thead>
              <tr>
                <SortHeading column="number" sort={shownSort} onSort={setSort} />
                <SortHeading column="name" sort={shownSort} onSort={setSort} />
                <SortHeading column="brand" sort={shownSort} onSort={setSort} />
                <SortHeading column="quantity" sort={shownSort} onSort={setSort} className="number"><Help about="I lager">Antalet på alla lagerplatser tillsammans. För en sats är det hur många som delarna räcker till. Välj artikeln för att se hur många som ligger var.</Help></SortHeading>
                <SortHeading column="price" sort={shownSort} onSort={setSort} className="number"><Help about="Pris">Det kunden betalar, inklusive moms.</Help></SortHeading>
                <SortHeading column="web" sort={shownSort} onSort={setSort}><Help about="Webben">Synlig betyder att kunder får se artikeln på hemsidan. Tomt betyder att bara personalen ser den.</Help></SortHeading>
              </tr>
            </thead>
            <tbody>
              {articles.map((a) => (
                <tr key={a.id} className={a.id === selected ? 'selected' : undefined} onClick={() => go(`articles/${a.id}`)}>
                  <td>
                    <button type="button" className="link" aria-pressed={a.id === selected}>{a.article_number}</button>
                  </td>
                  <td>{a.name}{a.is_kit && <> <span className="tag">Sats</span></>}</td>
                  <td>{a.brand}</td>
                  <td className="number" data-label="I lager">{a.total_quantity}</td>
                  <td className="number">{formatPrice(a.price_ore)}</td>
                  <td>{a.visible_on_web && !deleted ? 'Synlig' : ''}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {more && articles && (
          <button type="button" className="button quiet" onClick={() => load(articles.length + PAGE_SIZE)}>Visa fler</button>
        )}
        {articles && !deleted && !query.trim() && (
          <p><button type="button" className="link" onClick={() => show(true)}>Visa borttagna artiklar</button></p>
        )}
      </main>
      {selected !== undefined && (
        <ArticlePanel
          key={selected}
          id={selected === 'new' ? undefined : selected}
          onClose={() => go('articles')}
          onCreated={(id) => {
            goInstead(`articles/${id}`);
            void reload();
          }}
          onChanged={() => void reload()}
        />
      )}
    </div>
  );
}
