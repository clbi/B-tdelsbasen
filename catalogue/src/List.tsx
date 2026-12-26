import { useCallback, useEffect, useRef, useState } from 'react';
import { formatPrice, imageURL, PAGE_SIZE, searchArticles, type Article } from './api';
import { articlePath, Link, rememberQuery } from './route';

export function List({ active, initialQuery }: { active: boolean; initialQuery: string }) {
  const [query, setQuery] = useState(initialQuery);
  const [articles, setArticles] = useState<Article[]>();
  const [more, setMore] = useState(false);
  const [failed, setFailed] = useState(false);
  const latest = useRef<AbortController>(undefined);

  /** Loads the matches that follow those in already. A newer search replaces one that is still running. */
  const load = useCallback(async (already: Article[]) => {
    latest.current?.abort();
    const controller = new AbortController();
    latest.current = controller;
    try {
      const page = await searchArticles(query, already.length, controller.signal);
      setArticles([...already, ...page]);
      setMore(page.length === PAGE_SIZE);
      setFailed(false);
    } catch {
      if (!controller.signal.aborted) setFailed(true);
    }
  }, [query]);

  useEffect(() => {
    const timer = setTimeout(() => void load([]), 200);
    return () => clearTimeout(timer);
  }, [load]);

  useEffect(() => {
    if (active) document.title = 'Reservdelar | Stallarholmens Marin';
  }, [active]);

  // The logo leads to the whole list, also when a search is open.
  useEffect(() => {
    if (active) setQuery(initialQuery);
  }, [active, initialQuery]);

  function search(next: string) {
    setQuery(next);
    rememberQuery(next);
  }

  return (
    <main>
      <div className="hero">
        <h1>Hitta delen till din båt</h1>
        <input
          type="search"
          aria-label="Sök reservdel"
          placeholder="Motor, märke, del eller artikelnummer"
          value={query}
          onChange={(e) => search(e.target.value)}
        />
      </div>
      <div className="content">
        {failed && (
          <p className="error" role="alert">
            Delarna gick inte att hämta. <button type="button" className="button quiet" onClick={() => void load([])}>Försök igen</button>
          </p>
        )}
        {articles?.length === 0 && !failed && (
          <p className="empty">
            {query.trim() ? 'Ingen del matchar sökningen. Prova färre ord, eller ring oss så hjälper vi dig att hitta rätt.' : 'Här finns inga delar än. Ring oss så hjälper vi dig.'}
          </p>
        )}
        <ul className="grid">
          {articles?.map((a) => (
            <li key={a.id}>
              <Link className="card" href={articlePath(a.id)}>
                <Picture article={a} />
                <span className="name">{a.name}</span>
                <span className="muted">{[a.brand, a.article_number].filter(Boolean).join(' · ')}</span>
                <span className="price">{formatPrice(a.price_ore)}</span>
                <Availability article={a} />
              </Link>
            </li>
          ))}
        </ul>
        {more && articles && <button type="button" className="button quiet" onClick={() => void load(articles)}>Visa fler</button>}
      </div>
    </main>
  );
}

export function Picture({ article, large }: { article: Article; large?: boolean }) {
  const url = imageURL(article);
  return (
    <span className="picture">
      {url ? <img src={url} alt={large ? article.name : ''} loading={large ? 'eager' : 'lazy'} /> : <span>Bild saknas</span>}
    </span>
  );
}

export function Availability({ article }: { article: Article }) {
  return <span className={article.in_stock ? 'in-stock' : 'muted'}>{article.in_stock ? 'Finns i lager' : 'Inte i lager just nu'}</span>;
}
