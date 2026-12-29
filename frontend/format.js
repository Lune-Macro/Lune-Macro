// Number formatting shared by every page: 1,000 = 1K, 1,000,000 = 1M, 1,000,000,000 = 1B,
// 1,000,000,000,000 = 1T. Up to two decimals below 100 of a unit (1.47B), none from 100 up (472M),
// trailing zeros dropped (1K, not 1.00K), and a value that rounds up to 1000 of a unit moves to the
// next one (999,999 = 1M, not 1000K). The underlying numbers are never rounded.
(() => {
  const UNITS = [[1e12, "T"], [1e9, "B"], [1e6, "M"], [1e3, "K"]];
  function short(n) {
    n = Number(n) || 0;
    const sign = n < 0 ? "-" : "", a = Math.abs(n);
    if (a < 1000) return sign + (Number.isInteger(a) ? String(a) : String(+a.toFixed(a < 10 ? 1 : 0)));
    for (let i = 0; i < UNITS.length; i++) {
      const [v, s] = UNITS[i];
      if (a < v) continue;
      let x = a / v;
      let r = +x.toFixed(x >= 100 ? 0 : 2);
      if (r >= 1000 && i > 0) { const [v2, s2] = UNITS[i - 1]; r = +(a / v2).toFixed(2); return sign + r + s2; }
      return sign + r + s;
    }
    return sign + String(a);
  }
  const full = (n) => Math.round(Number(n) || 0).toLocaleString("en-US");
  window.LuneFmt = { short, full };
})();
