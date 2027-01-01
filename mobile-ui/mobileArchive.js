const endpoint = '/coddy/mobile/archive';
const chunkSize = 256 * 1024;
const maxBytes = 256 * 1024 * 1024;

function message(en, ru) {
  return document.documentElement.lang === 'ru' ? ru : en;
}

function validTransferID(id) {
  return typeof id === 'string' && id.length === 32 && /^[a-f0-9]{32}$/.test(id);
}

function abortError() {
  return new DOMException('Archive save cancelled', 'AbortError');
}

function handoff(id, filename, signal) {
  return new Promise((resolve, reject) => {
    const finish = error => {
      window.removeEventListener('coddy:archive-save-result', result);
      signal.removeEventListener('abort', abort);
      if (error) reject(error);
      else resolve();
    };
    const result = event => {
      if (event.detail?.id !== id) return;
      if (event.detail.status === 'saved') finish();
      else if (event.detail.status === 'cancelled') finish(abortError());
      else finish(new Error(message('Could not save ZIP. Check available storage and retry.', 'Не удалось сохранить ZIP. Проверьте свободное место и повторите попытку.')));
    };
    const abort = () => {
      finish(abortError());
      window.prompt('coddy:archive-cancel', id);
    };
    window.addEventListener('coddy:archive-save-result', result);
    signal.addEventListener('abort', abort, { once: true });
    try {
      if (window.prompt('coddy:archive-save', JSON.stringify({ id, filename })) !== 'queued') {
        finish(new Error(message('Could not open the system save picker. Retry when Coddy is in the foreground.', 'Не удалось открыть окно сохранения. Вернитесь в Coddy и повторите попытку.')));
      }
    } catch (error) { finish(error); }
  });
}

async function save(response, name, signal) {
  if (signal.aborted) throw abortError();
  if (!response.ok || !response.body || !/^application\/(zip|x-zip-compressed)(?:;|$)/i.test(response.headers.get('Content-Type') || '')) {
    throw new Error(message('Expected a ZIP response.', 'Ответ не содержит ZIP-архив.'));
  }
  const filename = typeof name === 'string' && name.length <= 120 && !/[\\/\x00-\x1f\x7f]/.test(name)
    && name.toLowerCase().endsWith('.zip') && !name.startsWith('.') ? name : 'coddy.zip';
  const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('');
  if (!validTransferID(id)) throw new Error('Invalid archive transfer ID');
  const path = `${endpoint}?id=${id}`;
  const reader = response.body.getReader();
  const cancel = () => { void reader.cancel().catch(() => {}); };
  signal.addEventListener('abort', cancel, { once: true });
  let ownsSlot = false;
  let saved = false;
  const send = async (method, body) => {
    if (signal.aborted) throw abortError();
    // Let creation settle before DELETE so cancellation cannot overtake POST.
    const creating = method === 'POST';
    if (creating) ownsSlot = true; // A lost response may still have created the slot.
    const result = await fetch(path, { method, body, signal: creating ? undefined : signal, credentials: 'same-origin', redirect: 'error' });
    if (creating && result.status === 409) ownsSlot = false;
    if (!result.ok) throw new Error(message('Could not stage ZIP. Check available storage and retry.', 'Не удалось подготовить ZIP. Проверьте свободное место и повторите попытку.'));
  };
  try {
    await send('POST');
    if (signal.aborted) throw abortError();
    const chunk = new Uint8Array(chunkSize);
    let used = 0;
    let total = 0;
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      total += value.byteLength;
      if (total > maxBytes) throw new Error(message('ZIP exceeds the 256 MiB transfer limit.', 'Размер ZIP превышает 256 МиБ.'));
      for (let offset = 0; offset < value.length;) {
        const count = Math.min(value.length - offset, chunk.length - used);
        chunk.set(value.subarray(offset, offset + count), used);
        offset += count;
        used += count;
        if (used === chunk.length) {
          await send('PUT', chunk);
          used = 0;
        }
      }
    }
    if (used) await send('PUT', chunk.subarray(0, used));
    await send('PATCH');
    if (signal.aborted) throw abortError();
    await handoff(id, filename, signal);
    saved = true;
  } catch (error) {
    if (signal.aborted) throw abortError();
    throw error;
  } finally {
    signal.removeEventListener('abort', cancel);
    cancel();
    if (ownsSlot && !saved) {
      try {
        await fetch(path, { method: 'DELETE', credentials: 'same-origin', redirect: 'error' });
      } catch {
        // Preserve the original outcome; the server also expires idle slots.
      }
    }
  }
}

// Only the packaged mobile UI contains this module; the host authenticates the
// staging endpoint and native code accepts only its single-use transfer ID.
if (location.protocol === 'http:' && location.hostname === '127.0.0.1') window.coddyArchiveSave = save;

let readingDrop = false;
window.addEventListener('coddy:import-zip-file', async event => {
  const { id, filename } = event.detail ?? {};
  if (!validTransferID(id)) return;
  event.preventDefault();
  if (readingDrop) {
    window.alert(message('A ZIP is already being read. Try again when it finishes.', 'ZIP уже загружается. Дождитесь окончания и повторите попытку.'));
    return;
  }
  readingDrop = true;
  try {
    const response = await fetch(`${endpoint}?drop=${id}`, { credentials: 'same-origin', redirect: 'error' });
    if (!response.ok) throw new Error('ZIP transfer expired');
    const name = typeof filename === 'string' && filename.length <= 120 && /\.zip$/i.test(filename) && !/[\\/\x00-\x1f\x7f]/.test(filename) ? filename : 'import.zip';
    const file = new File([await response.blob()], name, { type: 'application/zip' });
    if (window.dispatchEvent(new CustomEvent('coddy:import-zip', { detail: file, cancelable: true }))) {
      window.alert(message('Update Coddy to import ZIP files.', 'Обновите Coddy, чтобы импортировать ZIP.'));
    }
  } catch {
    window.alert(message('Could not read the ZIP. Choose it again.', 'Не удалось прочитать ZIP. Выберите его снова.'));
  } finally {
    readingDrop = false;
  }
});
