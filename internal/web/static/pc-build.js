for (const form of document.querySelectorAll('form[data-pc-build]')) {
  const prices = form.querySelectorAll('[data-part-price]');
  const total = form.querySelector('[data-build-total]');
  const format = new Intl.NumberFormat('ru-RU');

  function updateTotal() {
    let sum = 0;
    for (const input of prices) {
      const value = input.value.trim().replace(/[\s\u00a0\u202f]/g, '');
      if (/^[0-9]{1,8}$/.test(value) && Number(value) <= 10_000_000) {
        sum += Number(value);
      }
    }
    total.textContent = format.format(sum) + ' ₽';
  }

  form.addEventListener('input', updateTotal);
  updateTotal();
}
