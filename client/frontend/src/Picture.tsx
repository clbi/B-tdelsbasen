import { useRef, useState } from 'react';
import { ApiError, imageURL, post, setImage, type ArticleWithStock } from './api';
import { Help } from './Tip';
import { ErrorText, useAction } from './ui';

const MAX_SIDE = 1000;
const MAX_BYTES = 500_000; // the API refuses more

/** Makes a photo small enough to keep. Also leaves out where and when it was taken. */
async function shrink(file: File): Promise<Blob> {
  const picture = await createImageBitmap(file).catch(() => {
    throw new ApiError('bad_picture', 'the browser cannot read the file');
  });
  const scale = Math.min(1, MAX_SIDE / Math.max(picture.width, picture.height));
  const canvas = document.createElement('canvas');
  canvas.width = Math.max(1, Math.round(picture.width * scale));
  canvas.height = Math.max(1, Math.round(picture.height * scale));
  const context = canvas.getContext('2d')!;
  context.fillStyle = '#fff'; // JPEG has no transparency
  context.fillRect(0, 0, canvas.width, canvas.height);
  context.drawImage(picture, 0, 0, canvas.width, canvas.height);
  picture.close();
  for (const quality of [0.82, 0.6, 0.4]) {
    const jpeg = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/jpeg', quality));
    if (jpeg && jpeg.size <= MAX_BYTES) return jpeg;
  }
  throw new ApiError('bad_picture', 'the picture cannot be made small enough');
}

export function Picture({ article, onChanged }: { article: ArticleWithStock; onChanged: (article: ArticleWithStock) => void }) {
  const input = useRef<HTMLInputElement>(null);
  const [done, setDone] = useState('');
  const { busy, error, run } = useAction();
  const url = imageURL(article);

  const change = (action: () => Promise<ArticleWithStock>, message: string) => run(async () => {
    setDone('');
    onChanged(await action());
    setDone(message);
  });

  return (
    <section className="section" aria-label="Bild">
      <div className="with-help">
        <h3>Bild</h3>
        <Help about="Bild">En bild per artikel. Den sparas direkt. Kunderna ser den om artikeln syns på webben.</Help>
      </div>
      {url ? <img className="picture" src={url} alt={article.name} /> : <p className="hint">Artikeln har ingen bild än.</p>}
      <div className="actions">
        <input
          ref={input}
          className="file"
          type="file"
          accept="image/*"
          aria-label="Välj bildfil"
          tabIndex={-1}
          onChange={(e) => {
            const file = e.target.files?.[0];
            e.target.value = ''; // so that the same file can be chosen again
            if (file) void change(async () => setImage(article.id, await shrink(file)), 'Bilden är sparad.');
          }}
        />
        <button type="button" className="button quiet" disabled={busy} onClick={() => input.current?.click()}>
          {busy ? 'Sparar' : url ? 'Byt bild' : 'Lägg till bild'}
        </button>
        {url && (
          <button type="button" className="button quiet" disabled={busy} onClick={() => change(() => post(`/api/articles/${article.id}/image/delete`), 'Bilden är borttagen.')}>
            Ta bort bild
          </button>
        )}
      </div>
      <ErrorText>{error}</ErrorText>
      <p role="status" className="done">{done}</p>
    </section>
  );
}
