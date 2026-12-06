const buildMoneyFormat = new Intl.NumberFormat('ru-RU');
const buildRubles = amount => buildMoneyFormat.format(amount) + ' ₽';

function parseBuildRubles(raw) {
  const value = raw.trim();
  if (value === '') return null;
  if (!/^(?:[0-9]+|[0-9]{1,3}(?:[ \u00a0\u202f][0-9]{3})+)$/.test(value)) return NaN;
  const amount = Number(value.replace(/[ \u00a0\u202f]/g, ''));
  return amount <= 10_000_000 ? amount : NaN;
}

for (const form of document.querySelectorAll('form[data-pc-build]')) {
  const parts = [...form.querySelectorAll('[data-build-part]')];
  const preview = form.querySelector('[data-build-preview]');
  const extraInput = form.elements.namedItem('extra_cost');
  const budget = parseBuildRubles(form.dataset.buildBudget);
  const target = key => preview.querySelector('[data-build-' + key + ']');
  const total = target('total'), extras = target('extras'), final = target('final');
  const label = target('label'), status = target('status');

  function updateTotal() {
    let subtotal = 0, missing = 0;
    for (const part of parts) {
      const field = key => form.elements.namedItem(part.dataset[key]);
      const main = field('main').value.trim();
      const model = part.dataset.model ? field('model').value.trim() : '';
      const cost = parseBuildRubles(part.querySelector('[data-part-price]').value);
      if (part.hasAttribute('data-optional') && !main && !model && cost === null) continue;
      if (!main || cost === null || Number.isNaN(cost)) {
        missing++;
      }
      if (Number.isFinite(cost)) subtotal += cost;
    }

    const extra = parseBuildRubles(extraInput.value);
    const validExtra = Number.isFinite(extra);
    const sum = subtotal + (validExtra ? extra : 0);
    const complete = !missing && validExtra;
    total.textContent = buildRubles(subtotal);
    extras.textContent = validExtra ? buildRubles(extra) : extra === null ? 'Не указаны' : 'Проверьте сумму';
    label.textContent = complete ? 'Итого' : 'Промежуточный итог';
    final.textContent = buildRubles(sum);
    status.dataset.state = '';
    if (missing) {
      status.textContent = 'Деталей, которые нужно заполнить: ' + missing + '.';
    } else if (!validExtra) {
      status.textContent = extra === null ? 'Если дополнительных расходов нет, введите 0.' : 'Введите дополнительные расходы целым числом рублей.';
    } else if (!budget) {
      status.textContent = 'Укажите бюджет, чтобы сравнить его со сборкой.';
    } else if (sum > budget) {
      status.dataset.state = 'over';
      status.textContent = 'Выше бюджета на ' + buildRubles(sum - budget);
    } else {
      status.textContent = sum === budget ? 'Ровно в бюджете' : 'Остаток бюджета: ' + buildRubles(budget - sum);
    }
  }

  form.addEventListener('input', updateTotal);
  updateTotal();
  preview.hidden = false;
}

for (const form of document.querySelectorAll('form[data-pc-build]')) {
  const panel = form.querySelector('[data-compat-live]');
  function check(selector, label, left, right) {
    const result = panel.querySelector(selector);
    const a = form.elements.namedItem(left).value;
    const b = form.elements.namedItem(right).value;
    result.dataset.state = !a || !b ? 'unknown' : a === b ? 'match' : 'mismatch';
    const description = result.dataset.state === 'unknown' ? 'уточнить' :
      a === b ? 'совпадают (' + a + ')' : 'не совпадают (' + a + ' и ' + b + ')';
    result.textContent = label + ': ' + description + '.';
  }
  function updateCompatibility() {
    check('[data-compat-sockets]', 'Сокет процессора и платы', 'cpu_socket', 'board_socket');
    check('[data-compat-memory]', 'Тип памяти и платы', 'ram_type', 'board_ram_type');
  }
  form.addEventListener('change', updateCompatibility);
  updateCompatibility();
  panel.hidden = false;
}
