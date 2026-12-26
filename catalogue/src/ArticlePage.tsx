import { useEffect, useState } from 'react';
import { ApiError, formatPrice, getArticle, type Article } from './api';
import { firm } from './firm';
import { Availability, Picture } from './List';
import { Link, listPath } from './route';

export function ArticlePage({ id }: { id: number }) {
  const [article, setArticle] = useState<Article>();
  const [error, setError] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    getArticle(id, controller.signal).then(
      (found) => {
        setArticle(found);
        document.title = `${found.name} | ${firm.name}`;
      },
      (err) => {
        if (controller.signal.aborted) return;
        setError(err instanceof ApiError && err.code === 'not_found' ? 'Delen finns inte här längre.' : 'Delen gick inte att hämta. Ladda om sidan och försök igen.');
      },
    );
    return () => controller.abort();
  }, [id]);

  return (
    <main className="content">
      <p className="back"><Link href={listPath('')}>Alla delar</Link></p>
      {error && <p className="error" role="alert">{error}</p>}
      {article && (
        <article className="article">
          <Picture article={article} large />
          <div>
            <h1>{article.name}</h1>
            <p className="price">{formatPrice(article.price_ore)}</p>
            <Availability article={article} />
            <dl>
              <dt>Artikelnummer</dt>
              <dd>{article.article_number}</dd>
              {article.brand && <><dt>Märke</dt><dd>{article.brand}</dd></>}
              {article.fits && <><dt>Passar till</dt><dd>{article.fits}</dd></>}
            </dl>
            {article.description && <p className="description">{article.description}</p>}
            <section className="ask">
              <h2>Vill du ha den?</h2>
              <p>Hör av dig, så svarar vi om den passar din båt och när du kan hämta den.</p>
              <p className="ways">
                <a className="button" href={firm.phoneLink}>Ring {firm.phone}</a>
                <a className="button quiet" href={`mailto:${firm.email}?${mailSubject(article)}`}>Mejla oss</a>
              </p>
            </section>
          </div>
        </article>
      )}
    </main>
  );
}

const mailSubject = (a: Article) => `subject=${encodeURIComponent(`Fråga om ${a.name} (${a.article_number})`)}`;
