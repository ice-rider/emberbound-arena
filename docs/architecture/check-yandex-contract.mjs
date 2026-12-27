// Executable specification, not the production adapter. No network or SDK imports.
// Run with: node docs/architecture/check-yandex-contract.mjs
function expect(ok, name) {
  if (!ok) throw new Error(name);
}
function bridge(sdk) {
  const blockers = new Set(["menu"]);
  let ready = false;
  return {
    guest: true,
    language: ["ru", "en"].includes(sdk?.lang) ? sdk.lang : "en",
    purchases: false, // No integrator or keys in stage 00.
    interactive() {
      if (!ready) sdk?.ready();
      ready = true;
    },
    setBlocker(reason, value) {
      if (value) blockers.add(reason);
      else blockers.delete(reason);
    },
    active() { return ready && blockers.size === 0; },
  };
}

const log = [];
const guest = bridge(null);
guest.interactive();
guest.setBlocker("menu", false);
expect(guest.guest && guest.active() && !guest.purchases, "missing SDK: standalone remains playable");
const host = bridge({ lang: "ru", ready: () => log.push("ready") });
host.interactive();
host.interactive();
expect(log.length === 1 && host.language === "ru", "one ready and host locale");
host.setBlocker("platform", true);
host.setBlocker("platform", false);
expect(!host.active(), "platform resume cannot undo menu pause");
host.setBlocker("menu", false);
host.setBlocker("hidden", true);
host.setBlocker("platform", true);
host.setBlocker("platform", false);
expect(!host.active(), "resume cannot undo hidden document");
host.setBlocker("hidden", false);
expect(host.active(), "all pause reasons removed");

// Stub of the server proof-ingestion boundary, not a real cryptographic verifier.
// The map represents independently authenticated provider observations; a signed
// envelope is never passed to Reconcile as the key. Test fixtures own no secrets.
const orders = new Map([["order-A", { user: "fixture-A", sku: "coin" }]]);
const verifiedEnvelopes = new Map([
  ["fixture-ok", [{ token: "fixture-1", payload: "order-A", sku: "coin", status: "confirmed" }]],
  ["fixture-restore", [{ token: "fixture-1", payload: "order-A", sku: "coin", status: "confirmed" },
    { token: "fixture-2", payload: "order-A", sku: "coin", status: "waiting" },
    { token: "fixture-3", payload: "unknown", sku: "coin", status: "confirmed" }]],
  ["fixture-wrong-sku", [{ token: "fixture-4", payload: "order-A", sku: "bundle", status: "confirmed" }]],
]);
const lookup = new Map();
const ledger = new Set();

function reconcile(user, purchaseID) {
  const observation = lookup.get(purchaseID);
  if (!observation || observation.user !== user) return "rejected";
  if (observation.status !== "confirmed") return "pending";
  if (ledger.has(purchaseID)) return "alreadyGranted";
  ledger.add(purchaseID);
  return "granted";
}
function ingest(envelope, user) {
  const trusted = verifiedEnvelopes.get(envelope);
  if (!trusted) return { states: ["rejected"], consume: [] };
  const consume = [];
  const states = trusted.map(item => {
    const order = orders.get(item.payload);
    if (!order || order.user !== user || order.sku !== item.sku) return "rejected";
    const prior = lookup.get(item.token);
    if (prior && (prior.user !== order.user || prior.sku !== item.sku)) return "rejected";
    lookup.set(item.token, { user: order.user, sku: item.sku, status: item.status });
    const result = reconcile(user, item.token);
    if (result === "granted" || result === "alreadyGranted") consume.push(item.token);
    return result;
  });
  return { states, consume };
}
expect(ingest("browser-says-paid", "fixture-A").states[0] === "rejected", "callback not proof");
expect(reconcile("fixture-A", "fixture-ok") === "rejected", "envelope not purchase ID");
expect(ingest("fixture-ok", "fixture-B").states[0] === "rejected", "wrong account");
expect(ingest("fixture-wrong-sku", "fixture-A").states[0] === "rejected", "wrong SKU");
expect(ledger.size === 0, "no grants on unverified data");
const granted = ingest("fixture-ok", "fixture-A");
expect(granted.states[0] === "granted" && granted.consume[0] === "fixture-1", "verified lookup grants");
const restored = ingest("fixture-restore", "fixture-A");
expect(restored.states.join() === "alreadyGranted,pending,rejected", "restore validates each item");
expect(restored.consume.join() === "fixture-1" && ledger.size === 1, "only durable grant consumable; no double grant");
console.log("platform contract: 13 fixture assertions passed");
