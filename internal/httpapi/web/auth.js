const button = document.getElementById('go');
const status = document.getElementById('status');

const messages = {
  invalid_invite: 'Länken har redan använts eller är för gammal. Be en kollega om en ny.',
  login_failed: 'Din passkey godkändes inte. Försök igen, eller be en kollega om en ny länk.',
};

async function post(path, body) {
  const res = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (res.status === 204) return null;
  const data = await res.json();
  if (!res.ok) throw Object.assign(new Error(data.message), { code: data.code });
  return data;
}

function explain(err) {
  if (messages[err.code]) return messages[err.code];
  if (err.name === 'NotAllowedError') return 'Det avbröts eller tog för lång tid. Försök igen.';
  if (err.name === 'InvalidStateError') return 'Den här enheten har redan en passkey för ditt konto.';
  return 'Något gick fel. Försök igen om en stund.';
}

async function register() {
  const invite = location.hash.slice(1);
  const { id, options } = await post('api/passkeys/register/begin', { invite });
  const credential = await navigator.credentials.create({
    publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options),
  });
  await post('api/passkeys/register/finish', { invite, ceremony_id: id, credential: credential.toJSON() });
  button.hidden = true;
  status.textContent = 'Klart. Nu kan du logga in på den här enheten, både här på webben och i Windowsprogrammet.';
  document.getElementById('open').hidden = false;
}

async function login({ port, state, challenge }) {
  const { id, options } = await post('api/passkeys/login/begin', {});
  const credential = await navigator.credentials.get({
    publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options),
  });
  const { code } = await post('api/passkeys/login/finish', {
    ceremony_id: id,
    credential: credential.toJSON(),
    code_challenge: challenge,
  });
  button.hidden = true;
  status.textContent = 'Du är inloggad och kan gå tillbaka till programmet.';
  // Always this computer, so that a crafted link can't send the code elsewhere.
  location.assign(`http://127.0.0.1:${port}/callback?${new URLSearchParams({ code, state })}`);
}

// authorize lets an AI assistant in. The server decides where to go next.
async function authorize(request) {
  const { id, options } = await post('api/passkeys/login/begin', {});
  const credential = await navigator.credentials.get({
    publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options),
  });
  const { redirect } = await post('api/approve', { ...request, ceremony_id: id, credential: credential.toJSON() });
  button.hidden = true;
  status.textContent = 'Klart. Du skickas tillbaka.';
  location.assign(redirect);
}

// authorizeRequest is what the assistant put in the address, which the server has checked.
function authorizeRequest() {
  const params = new URLSearchParams(location.search);
  return Object.fromEntries(['client_id', 'redirect_uri', 'code_challenge', 'state', 'resource'].map((key) => [key, params.get(key) ?? '']));
}

// loginRequest returns what the program put in the address, or null if the page was opened by hand.
function loginRequest() {
  const params = new URLSearchParams(location.search);
  const port = Number(params.get('port'));
  const state = params.get('state');
  const challenge = params.get('code_challenge');
  if (!Number.isInteger(port) || port < 1024 || port > 65535 || !state || !challenge) return null;
  return { port, state, challenge };
}

function start(action) {
  button.addEventListener('click', async () => {
    button.disabled = true;
    status.textContent = '';
    try {
      await action();
    } catch (err) {
      console.error(err);
      status.textContent = explain(err);
    } finally {
      button.disabled = false;
    }
  });
}

function refuse(message) {
  button.hidden = true;
  status.textContent = message;
}

if (!window.PublicKeyCredential?.parseCreationOptionsFromJSON) {
  refuse('Webbläsaren stöder inte passkeys. Uppdatera den, eller använd Edge eller Chrome.');
} else if (document.body.dataset.page === 'register') {
  if (location.hash.length > 1) start(register);
  else refuse('Länken är inte komplett. Öppna hela länken du fick.');
} else if (document.body.dataset.page === 'authorize') {
  const request = authorizeRequest();
  document.getElementById('app').textContent = { claude: 'Claude', chatgpt: 'ChatGPT' }[request.client_id];
  document.getElementById('host').textContent = new URL(request.redirect_uri).hostname;
  start(() => authorize(request));
} else {
  const request = loginRequest();
  if (request) start(() => login(request));
  else refuse('Öppna Båtdelsbasen på datorn och välj Logga in där.');
}
