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

// Stub of the *server* verifier, not something available to a real browser.
// Verification fixes subject, product and token from trusted provider data.
const provider = new Map([["fixture-ok", { user: "fixture-A", sku: "coin", id: "fixture-1" }]]);
const ledger = new Set();
function reconcile(claim, user, sku) {
  const proof = provider.get(claim);
  if (!proof || proof.user !== user || proof.sku !== sku) return "rejected";
  if (ledger.has(proof.id)) return "alreadyGranted";
  ledger.add(proof.id);
  return "granted";
}
expect(reconcile("browser-says-paid", "fixture-A", "coin") === "rejected", "callback not proof");
expect(reconcile("fixture-ok", "fixture-B", "coin") === "rejected", "wrong account");
expect(reconcile("fixture-ok", "fixture-A", "bundle") === "rejected", "wrong SKU");
expect(ledger.size === 0, "no grants on unverified data");
expect(reconcile("fixture-ok", "fixture-A", "coin") === "granted", "server evidence grants once");
expect(reconcile("fixture-ok", "fixture-A", "coin") === "alreadyGranted" && ledger.size === 1, "restore after lost response");
console.log("platform contract: 11 fixture assertions passed");
