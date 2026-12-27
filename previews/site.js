const query = new URLSearchParams(location.search);
document.documentElement.toggleAttribute('data-thumbnail', query.get('thumbnail') === '1');
const language = document.querySelector('#language');

function currentLanguage() {
  return document.documentElement.lang === 'en' ? 'en' : 'zh';
}

function applyLanguage(value) {
  const english = value === 'en';
  document.documentElement.lang = english ? 'en' : 'zh-CN';
  language.textContent = english ? '中文' : 'EN';
  language.setAttribute('aria-label', english ? '切换为中文' : 'Switch to English');
  document.querySelectorAll('.thumbnail iframe').forEach((frame) => {
    const url = new URL(frame.src);
    if (url.searchParams.get('lang') !== value) {
      url.searchParams.set('lang', value);
      frame.src = url.href;
    }
  });
}

function preferredLanguage() {
  try {
    return localStorage.getItem('plaindrop-preview-language');
  } catch {
    return null;
  }
}

applyLanguage(query.get('lang') || preferredLanguage() || 'zh');
language.addEventListener('click', () => {
  const value = currentLanguage() === 'en' ? 'zh' : 'en';
  try {
    localStorage.setItem('plaindrop-preview-language', value);
  } catch {
    // Switching still works on the current page.
  }
  applyLanguage(value);
  updateDemo();
});

const source = document.querySelector('[data-source]');
const result = document.querySelector('[data-result]');
const run = document.querySelector('[data-run]');
const reset = document.querySelector('[data-reset]');
const status = document.querySelector('[data-status]');
let cleaned = false;

function updateDemo(announce = false) {
  if (!source) return;
  const english = currentLanguage() === 'en';
  const localized = english ? 'en' : 'zh-CN';
  const text = [...source.querySelectorAll('[lang="' + localized + '"]')]
    .map((line) => line.textContent.trim())
    .join('\n');
  result.textContent = cleaned ? text : english ? 'Run the sample to see the plain text.' : '运行示例以查看纯文本。';
  result.toggleAttribute('data-empty', !cleaned);
  reset.disabled = !cleaned;
  if (announce) {
    status.textContent = cleaned
      ? english ? 'Plain text generated.' : '已生成纯文本。'
      : english ? 'Demo reset.' : '演示已重置。';
  }
}

if (source) {
  run.addEventListener('click', () => {
    cleaned = true;
    updateDemo(true);
  });
  reset.addEventListener('click', () => {
    run.focus();
    cleaned = false;
    updateDemo(true);
  });
  document.querySelector('[data-keyboard]')?.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && cleaned) {
      event.preventDefault();
      reset.click();
    }
  });
  updateDemo();
}

const gallery = document.querySelector('.gallery');
if (gallery) {
  const controls = [...document.querySelectorAll('[data-view]')];
  const previews = [...gallery.querySelectorAll('[data-preview]')];
  for (const control of controls) {
    control.addEventListener('click', () => {
      const view = control.dataset.view;
      for (const option of controls) option.setAttribute('aria-pressed', option === control);
      gallery.classList.toggle('is-single', view !== 'all');
      for (const preview of previews) preview.hidden = view !== 'all' && preview.dataset.preview !== view;
    });
  }
}
