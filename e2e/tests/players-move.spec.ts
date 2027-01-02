import { expect, type Browser, type Page } from "@playwright/test";
import { test } from "./diagnostics";

import { passTurnsToAndWait } from "./combat-support";
import { beginFogCombat, sessionRoute, tableForFog } from "./fog-support";
import { endOpenSessionRPC, openSessionPage } from "./live-session-support";
import { movingTable, tapSquare } from "./move-support";
import { proneRPC } from "./move-ways-support";
import { vexTable } from "./players-page-support";
import { newSignedInContext } from "./support";

// "Mover" and the turn's bar while a choice on the map is open (#2055).

const faces = {
  Pensantus: 20,
  "Capitão Goblin": 15,
  "Goblin 1": 5,
  "Goblin 2": 4,
};

const phones = [
  { width: 390, height: 844 },
  { width: 390, height: 640 },
  { width: 320, height: 640 },
];

const surface = (p: Page) => p.getByRole("group", { name: /Mapa de batalha/ });

/** The page does not scroll, the whole map is in view over the dock, "−" is off; "+" then pans. */
async function wholeMapThenPans(p: Page): Promise<void> {
  await expect(surface(p)).toBeVisible();
  await expect
    .poll(() =>
      p.evaluate(
        () => document.scrollingElement!.scrollHeight <= window.innerHeight,
      ),
    )
    .toBe(true);
  const map = (await surface(p).boundingBox())!;
  const dock = (await p
    .locator(".move__dock")
    .locator(".move__foot")
    .boundingBox())!;
  const view = p.viewportSize()!;
  expect(map.x).toBeGreaterThanOrEqual(0);
  expect(map.y).toBeGreaterThanOrEqual(0);
  expect(map.x + map.width).toBeLessThanOrEqual(view.width + 0.5);
  expect(map.y + map.height).toBeLessThanOrEqual(dock.y + 0.5);
  await expect(
    p.getByRole("button", { name: "Afastar o mapa" }),
  ).toHaveAttribute("aria-disabled", "true");
  await p.getByRole("button", { name: "Aproximar o mapa" }).click();
  await expect
    .poll(() =>
      p
        .locator(".move__scroll")
        .evaluate(
          (el) =>
            el.scrollWidth > el.clientWidth ||
            el.scrollHeight > el.clientHeight,
        ),
    )
    .toBe(true);
}

for (const viewport of phones) {
  test(
    `"Mover" abre com o mapa inteiro e sem rolar a página (${viewport.width}x${viewport.height})`,
    { tag: ["@MR-034", "@RN-21"] },
    async ({ browser }) => {
      test.setTimeout(180_000);
      const t = await movingTable(
        browser,
        `Mapa inteiro ${viewport.width}x${viewport.height}`,
        faces,
        { viewport },
      );
      try {
        await openSessionPage(t.p, t.campaignId);
        await t.p.getByRole("button", { name: "Mover", exact: true }).click();
        await expect(
          t.p.getByRole("heading", { name: "Mover Pensantus" }),
        ).toBeVisible();
        await expect(t.p.getByText("Sua vez · Rodada 1")).toBeVisible();
        await wholeMapThenPans(t.p);
        // "Mover para cá" is whole: its words fit its box.
        expect(
          await t.p
            .getByRole("button", { name: "Mover para cá" })
            .evaluate(
              (el) =>
                el.scrollHeight <= el.getBoundingClientRect().height + 0.5,
            ),
        ).toBe(true);
      } finally {
        await t.done();
      }
    },
  );
}

test(
  '"Mover" num tablet: a doca no pé da tela, com o mapa, a legenda, o zoom e a regra inteiros acima dela (768x1024)',
  { tag: ["@MR-034", "@RN-21"] },
  async ({ browser }) => {
    test.setTimeout(180_000);
    const t = await movingTable(browser, "Tablet", faces, {
      viewport: { width: 768, height: 1024 },
    });
    try {
      await openSessionPage(t.p, t.campaignId);
      await t.p.getByRole("button", { name: "Mover", exact: true }).click();
      await expect(surface(t.p)).toBeVisible();
      const dock = t.p.locator(".move__dock");
      // The page's footer may stand under the fold; the dock's foot is on the screen's foot.
      await expect
        .poll(async () =>
          Math.round(
            (await dock.boundingBox())!.y + (await dock.boundingBox())!.height,
          ),
        )
        .toBe(1024);
      const top = (await dock.boundingBox())!.y;
      for (const above of [
        surface(t.p),
        t.p.locator(".move__legend"),
        t.p.getByRole("group", { name: "Zoom do mapa" }),
        t.p.locator(".move__rule"),
      ]) {
        const box = (await above.boundingBox())!;
        expect(box.y).toBeGreaterThanOrEqual(0);
        expect(box.y + box.height).toBeLessThanOrEqual(top + 0.5);
      }
    } finally {
      await t.done();
    }
  },
);

const away: Record<string, [number, number]> = {
  Pensantus: [3, 7],
  "Capitão Goblin": [15, 2],
  "Goblin 1": [16, 3],
  "Goblin 2": [17, 2],
};

const noScroll = (p: Page) =>
  expect
    .poll(() =>
      p.evaluate(
        () => document.scrollingElement!.scrollHeight <= window.innerHeight,
      ),
    )
    .toBe(true);

for (const viewport of [phones[0], phones[1]]) {
  test(
    `caído, "Mover" diz o rastejo, levanta ali e não rola a página (${viewport.width}x${viewport.height})`,
    { tag: ["@MR-034", "@RN-21"] },
    async ({ browser }) => {
      test.setTimeout(180_000);
      const t = await movingTable(
        browser,
        `Caído ${viewport.width}x${viewport.height}`,
        faces,
        { viewport, at: away },
      );
      try {
        await openSessionPage(t.p, t.campaignId);
        await proneRPC(t.m, t.campaignId, "Pensantus");
        await t.p.getByRole("button", { name: "Mover", exact: true }).click();
        await expect(
          t.p.getByText(/^Rastejando, cada metro conta dobrado: até\s/),
        ).toBeVisible();
        await noScroll(t.p);
        await tapSquare(t.p, 4, 7);
        await expect(
          t.p.getByRole("button", { name: "Mover para cá" }),
        ).toBeEnabled();
        await noScroll(t.p);
        await t.p
          .getByRole("button", { name: "Levantar-se", exact: true })
          .click();
        await expect(
          t.p.getByText(/^Pensantus se levantou\. Restam\s/),
        ).toBeAttached();
        await expect(
          t.p.getByRole("heading", { name: "Mover Pensantus" }),
        ).toBeFocused();
        await expect(t.p.getByText(/^Rastejando/)).toHaveCount(0);
        await expect(t.p.getByText(/se\smoveu/)).toHaveCount(0);
        await expect(
          t.p.getByRole("button", { name: "Mover para cá" }),
        ).toBeDisabled();
        await noScroll(t.p);
      } finally {
        await t.done();
      }
    },
  );
}

test(
  "caído sem movimento para se levantar, o botão fica desligado com o motivo",
  { tag: ["@RN-21"] },
  async ({ browser }) => {
    test.setTimeout(180_000);
    const t = await movingTable(browser, "Caído sem movimento", faces, {
      viewport: phones[0],
      at: away,
    });
    try {
      await openSessionPage(t.p, t.campaignId);
      await t.p.getByRole("button", { name: "Mover", exact: true }).click();
      await tapSquare(t.p, 7, 7);
      await t.p.getByRole("button", { name: "Mover para cá" }).click();
      await proneRPC(t.m, t.campaignId, "Pensantus");
      await t.p.getByRole("button", { name: "Mover", exact: true }).click();
      await expect(t.p.getByText(/Faltam\s.*\sde\smovimento\./)).toBeVisible();
      await expect(
        t.p.getByRole("button", { name: "Levantar-se", exact: true }),
      ).toHaveAttribute("aria-disabled", "true");
    } finally {
      await t.done();
    }
  },
);

/** The master, Pensantus's player and Toren's at the cave with the fog on, on Pensantus's turn. */
async function atFogTable(
  browser: Browser,
  name: string,
  viewport: { width: number; height: number },
  body: (p: Page) => Promise<void>,
): Promise<void> {
  const master = await newSignedInContext(browser, "Mestre Teste");
  const pensantus = await newSignedInContext(browser, "Jogador Teste", {
    viewport,
  });
  const toren = await newSignedInContext(browser, "E-mail Não Verificado");
  const [mp, ap, bp] = await Promise.all([
    master.newPage(),
    pensantus.newPage(),
    toren.newPage(),
  ]);
  let campaignId = "";
  try {
    await Promise.all([mp.goto("/"), ap.goto("/"), bp.goto("/")]);
    const table = await tableForFog(mp, ap, bp, `${name} ${Date.now()}`, {});
    campaignId = table.campaignId;
    await beginFogCombat(mp, table);
    await ap.goto(sessionRoute(campaignId));
    await body(ap);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(mp, campaignId);
    }
    await Promise.all([master.close(), pensantus.close(), toren.close()]);
  }
}

test(
  '"Mover" abre com o que se conhece do mapa inteiro e sem rolar, num mapa com névoa',
  { tag: ["@MR-036", "@RN-10"] },
  async ({ browser }) => {
    test.setTimeout(240_000);
    await atFogTable(
      browser,
      "Mapa conhecido",
      { width: 390, height: 844 },
      async (p) => {
        await p.getByRole("button", { name: "Mover", exact: true }).click();
        await wholeMapThenPans(p);
      },
    );
  },
);

test(
  'um token solto num quadrado nunca visto abre "Mover" com ele escolhido',
  { tag: ["@MR-036", "@RN-10"] },
  async ({ browser }) => {
    test.setTimeout(240_000);
    await atFogTable(
      browser,
      "Solto no escuro",
      { width: 1280, height: 900 },
      async (p) => {
        const token = (await p
          .locator(".cm__tk--movable")
          .first()
          .boundingBox())!;
        const map = (await surface(p).boundingBox())!;
        await p.mouse.move(
          token.x + token.width / 2,
          token.y + token.height / 2,
        );
        await p.mouse.down();
        // The window keeps two squares nobody saw around what was seen: its corner is one of them.
        await p.mouse.move(map.x + 4, map.y + 4, { steps: 8 });
        await p.mouse.up();
        await expect(
          p.getByRole("heading", { name: "Mover Pensantus" }),
        ).toBeVisible();
        await expect(
          p
            .getByRole("list", { name: "Legenda do mapa" })
            .getByText("Quadrado escolhido"),
        ).toBeVisible();
      },
    );
  },
);

test(
  'a barra da vez não cobre o mapa enquanto se escolhe o alvo, e volta a grudar depois de "Cancelar"',
  { tag: ["@MR-014"] },
  async ({ browser }) => {
    test.setTimeout(180_000);
    const t = await vexTable(browser, "Barra e alvo", { playerWidth: 1280 });
    const p = t.p;
    try {
      await p.setViewportSize({ width: 1280, height: 600 });
      await openSessionPage(p, t.campaignId);
      await passTurnsToAndWait(t.m, t.campaignId, "Vex", p);
      const bar = p.getByRole("region", { name: "Vez no combate" });
      const card = p.locator("app-combat-map-card");
      const scrollDown = () =>
        p.evaluate(() =>
          window.scrollTo(0, document.scrollingElement!.scrollHeight),
        );
      await p
        .getByRole("button", { name: /^Atacar com / })
        .first()
        .click();
      await expect(card).toContainText("Toque no alvo");
      await scrollDown();
      const barBox = (await bar.boundingBox())!;
      expect(barBox.y + barBox.height).toBeLessThanOrEqual(
        (await card.boundingBox())!.y + 0.5,
      );
      await p.getByRole("button", { name: "Cancelar" }).click();
      await scrollDown();
      await expect(bar).toBeInViewport({ ratio: 1 });
    } finally {
      await t.done().catch(() => undefined);
    }
  },
);
