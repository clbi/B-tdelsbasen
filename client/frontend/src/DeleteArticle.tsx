import { useState } from 'react';
import { post, type ArticleWithStock } from './api';
import { formatTime } from './format';
import { Help } from './Tip';
import { ErrorText, useAction } from './ui';

type Props = { article: ArticleWithStock; onChanged: (article: ArticleWithStock) => void };

export function DeleteArticle({ article, onChanged }: Props) {
  const [confirming, setConfirming] = useState(false);
  const { busy, error, run } = useAction();
  const left = article.total_quantity;

  return (
    <section className="section" aria-label="Ta bort artikeln">
      <div className="with-help">
        <h3>Ta bort artikeln</h3>
        <Help about="Ta bort artikeln">När ni inte ska ha delen i registret mer, eller om den lades upp av misstag. Det ni har sålt är kvar under Statistik. Du kan lägga tillbaka artikeln senare. Tar du bort en sats är delarna kvar.</Help>
      </div>
      {!confirming && (
        <div className="actions">
          <button type="button" className="button quiet" onClick={() => setConfirming(true)}>Ta bort artikeln</button>
        </div>
      )}
      {confirming && (
        <div className="notice" role="alertdialog" aria-label="Ta bort artikeln">
          {left > 0 && !article.is_kit && (
            <p>
              <strong>Det finns {left} kvar i lager.</strong> De försvinner ur lagervärdet, men räknas inte som sålda eller slängda.
              Är de det, tryck på Avbryt och använd Minska antal först.
            </p>
          )}
          <p>Artikeln försvinner ur registret{article.visible_on_web && ' och från webben'}. Försäljningen är kvar under Statistik, och du kan lägga tillbaka artikeln.</p>
          <div className="actions">
            <button type="button" className="button danger" disabled={busy} onClick={() => run(async () => onChanged(await post(`/api/articles/${article.id}/delete`)))}>Ja, ta bort</button>
            <button type="button" className="button quiet" disabled={busy} onClick={() => setConfirming(false)}>Avbryt</button>
          </div>
        </div>
      )}
      <ErrorText>{error}</ErrorText>
    </section>
  );
}

/** Shown instead of everything that can be changed. */
export function Deleted({ article, onChanged }: Props) {
  const { busy, error, run } = useAction();
  return (
    <section className="section" aria-label="Borttagen">
      <div className="notice" role="status">
        <p><strong>Artikeln är borttagen</strong> sedan {formatTime(article.deleted_at!)}. Artikelnumret var {article.article_number}.</p>
        <p>Lägger du tillbaka den blir den som förut{article.total_quantity > 0 && `, ${article.is_kit ? `och delarna räcker till ${article.total_quantity}` : `med ${article.total_quantity} i lager`}`}{article.visible_on_web && ' och synlig på webben'}.</p>
        <div className="actions">
          <button type="button" className="button" disabled={busy} onClick={() => run(async () => onChanged(await post(`/api/articles/${article.id}/restore`)))}>Lägg tillbaka</button>
        </div>
      </div>
      <ErrorText>{error}</ErrorText>
    </section>
  );
}
