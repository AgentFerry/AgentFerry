// ownLine: an account card's line saying how many of the period's
// requests to it agentferry made by itself (#1839), from the Overview's
// summary: the account's own, or for a card of no account the provider's.
// app.js imports this when it draws the Usage page's cards, so it weighs
// nothing on the core.
window.ownLine = function (sub) {
  const user = (sub.user || "").toLowerCase();
  let n = 0;
  for (const g of usage?.accounts || []) {
    if (g.provider === sub.provider && (!user || (g.account || "").toLowerCase() === user)) n += g.own?.calls || 0;
  }
  if (!n) return null;
  const line = el("div", "quota-own");
  line.append(ownBadge(), el("span", "", t(n === 1 ? "{n} request in this period was agentferry's own" : "{n} requests in this period were agentferry's own", { n: fmtN(n) })));
  line.title = ownWhy();
  return line;
};
