import { useCallback, useEffect, useState } from 'react';
import { get, post, put, type ArticleInput, type ArticleWithStock } from './api';
import { Deleted, DeleteArticle } from './DeleteArticle';
import { formatPrice, priceToText, textToPrice } from './format';
import { History } from './History';
import { Contents, KitStock } from './Kit';
import { Picture } from './Picture';
import { Stock } from './Stock';
import { Help } from './Tip';
import { ErrorText, Field, TextField, useAction } from './ui';

type Props = {
  /** Missing for a new article. */
  id?: number;
  onClose: () => void;
  onCreated: (id: number) => void;
  onChanged: () => void;
};

export function ArticlePanel({ id, onClose, onCreated, onChanged }: Props) {
  const [article, setArticle] = useState<ArticleWithStock>();
  const { error, run } = useAction();

  useEffect(() => {
    if (id !== undefined) void run(async () => setArticle(await get<ArticleWithStock>(`/api/articles/${id}`)));
    // The panel is made anew for every article.
  }, []);

  const changed = useCallback((next: ArticleWithStock) => {
    setArticle(next);
    onChanged();
  }, [onChanged]);

  /** The article, unless it is deleted and can't be changed. */
  const current = article?.deleted_at ? undefined : article;

  return (
    <aside className="panel" aria-label={article ? article.name : 'Ny artikel'}>
      <div className="panel-head">
        <h2>{id === undefined ? 'Ny artikel' : article?.name}</h2>
        <button type="button" className="button quiet" onClick={onClose}>Stäng</button>
      </div>
      <ErrorText>{error}</ErrorText>
      {article?.deleted_at && <Deleted article={article} onChanged={changed} />}
      {current && (current.parts?.length
        ? <KitStock article={current} parts={current.parts} onChanged={changed} />
        : <Stock article={current} onChanged={changed} />)}
      {current && <Contents article={current} onChanged={changed} />}
      {(current || id === undefined) && (
        <ArticleForm article={current} onSaved={current ? changed : (created) => onCreated(created.id)} />
      )}
      {current && <Picture article={current} onChanged={changed} />}
      {current && <DeleteArticle article={current} onChanged={changed} />}
      {article && <History article={article} />}
    </aside>
  );
}

function ArticleForm({ article, onSaved }: { article?: ArticleWithStock; onSaved: (saved: ArticleWithStock) => void }) {
  const [number, setNumber] = useState(article?.article_number ?? '');
  const [name, setName] = useState(article?.name ?? '');
  const [brand, setBrand] = useState(article?.brand ?? '');
  const [fits, setFits] = useState(article?.fits ?? '');
  const [description, setDescription] = useState(article?.description ?? '');
  const [price, setPrice] = useState(priceToText(article?.price_ore ?? null));
  const [purchasePrice, setPurchasePrice] = useState(priceToText(article?.purchase_price_ore ?? null));
  const [visible, setVisible] = useState(article?.visible_on_web ?? false);
  const [saved, setSaved] = useState(false);
  const { busy, error, setError, submit } = useAction();

  async function save() {
    setSaved(false);
    const price_ore = textToPrice(price);
    const purchase_price_ore = textToPrice(purchasePrice);
    if (price_ore === undefined || purchase_price_ore === undefined) {
      setError('Skriv priset i kronor, till exempel 349,50.');
      return;
    }
    if (visible && price_ore === null) {
      setError('Artikeln behöver ett pris för att synas på webben.');
      return;
    }
    const input: ArticleInput = {
      article_number: number, name, brand, fits, description, price_ore, purchase_price_ore, visible_on_web: visible,
    };
    onSaved(article
      ? await put<ArticleWithStock>(`/api/articles/${article.id}`, input)
      : await post<ArticleWithStock>('/api/articles', input));
    setSaved(true);
  }

  return (
    <form className="section" onSubmit={submit(save)} onChange={() => setSaved(false)}>
      {article ? <h3>Uppgifter</h3> : <p>Bara artikelnummer och benämning måste fyllas i. Resten kan du lägga till senare. Ska artikeln bestå av andra artiklar väljer du dem när den är upplagd.</p>}
      <div className="columns">
        <TextField label="Artikelnummer" value={number} onChange={setNumber} help="Numret på förpackningen eller i tillverkarens katalog. Varje nummer kan bara finnas en gång i registret." required autoFocus={!article} />
        <TextField label="Märke" value={brand} onChange={setBrand} help="Den som har tillverkat delen, till exempel Volvo Penta." />
      </div>
      <TextField label="Benämning" value={name} onChange={setName} help="Det ni kallar delen, till exempel Impeller 6-blad. Skriv ord som ni brukar söka på." required />
      <TextField label="Passar till" value={fits} onChange={setFits} help="Motorer eller båtar som delen passar till. Sökningen letar här också, så att du kan hitta delen på motorns namn." />
      <Field label="Beskrivning" help="Annat som är bra att veta, till exempel mått eller vad som ingår. Kunderna ser texten om artikeln syns på webben. Sökningen letar här också.">
        {(id) => <textarea id={id} value={description} onChange={(e) => setDescription(e.target.value)} />}
      </Field>
      <div className="columns">
        <TextField label="Pris inkl. moms, kr" value={price} onChange={setPrice} help="Det kunden betalar, i kronor med moms. Till exempel 349,50." inputMode="decimal" />
        {article?.is_kit ? (
          <div className="field">
            <div className="with-help">
              <strong>Inköpspris</strong>
              <Help about="Inköpspris">Räknas ut från delarna som ingår. Visas bara för personalen, aldrig på webben.</Help>
            </div>
            <span>{article.purchase_price_ore === null ? 'Någon del saknar inköpspris' : formatPrice(article.purchase_price_ore)}</span>
          </div>
        ) : (
          <TextField label="Inköpspris, kr" value={purchasePrice} onChange={setPurchasePrice} help="Det firman betalade för delen. Visas bara för personalen, aldrig på webben." inputMode="decimal" />
        )}
      </div>
      <div className="with-help">
        <label className="check">
          <input type="checkbox" checked={visible} onChange={(e) => setVisible(e.target.checked)} />
          Syns på webben
        </label>
        <Help about="Syns på webben">Med kryss får kunder se artikeln på hemsidan: bild, benämning, nummer, märke, beskrivning, pris och om den finns i lager. De ser aldrig inköpspris, plats eller antal. Den behöver ett pris först. Utan kryss ser bara personalen den.</Help>
      </div>
      <ErrorText>{error}</ErrorText>
      <div className="actions">
        <button className="button" disabled={busy}>{article ? 'Spara uppgifter' : 'Lägg upp artikel'}</button>
        <span role="status">{saved && 'Sparat'}</span>
      </div>
    </form>
  );
}
