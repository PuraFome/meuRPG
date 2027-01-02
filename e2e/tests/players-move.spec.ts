import { expect, type Browser, type Page } from "@playwright/test";
import { test } from "./diagnostics";

import { passTurnsToAndWait } from "./combat-support";
import { beginFogCombat, sessionRoute, tableForFog } from "./fog-support";
import { endOpenSessionRPC, openSessionPage } from "./live-session-support";
import { movingTable, paintRPC, pickRadio, tapSquare } from "./move-support";
import { proneRPC } from "./move-ways-support";
import { vexTable } from "./players-page-support";
import { fireReadied, moveWindow, readyMapTable } from "./ready-map-support";
import { boxOf, callRPC, newSignedInContext } from "./support";
import { trapRPC } from "./trap-support";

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
        // Until the icons' font is here, the map's header is two lines and the map stands lower.
        await expect(surface(p)).toBeVisible();
        await p.evaluate(() => document.fonts.ready.then(() => undefined));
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

/** The map's box, one square's and the page's scroll, read at one moment: what a tap must not change, to the pixel. */
const still = (p: Page) =>
  surface(p).evaluate((map) => {
    const box = (el: Element) => {
      const { x, y, width, height } = el.getBoundingClientRect();
      return { x, y, width, height };
    };
    return {
      map: box(map),
      square: box(map.querySelector(".cm__tk")!),
      scrollY: window.scrollY,
    };
  });

/** Standing, and prone: how the character gets there, and what the opened page shows of it. */
const postures = [
  {
    told: "",
    prepare: () => Promise.resolve(),
    opened: () => Promise.resolve(),
  },
  {
    told: ", caído",
    prepare: (m: Page, campaignId: string) =>
      proneRPC(m, campaignId, "Pensantus"),
    opened: async (p: Page) => {
      await expect(
        p.getByRole("button", { name: "Levantar-se", exact: true }),
      ).toBeVisible();
      await expect(p.getByText(/Depois restam/)).toBeVisible();
    },
  },
];

/** The page is still settling while two reads in a row differ. */
async function settled(p: Page): Promise<void> {
  let last = "";
  await expect
    .poll(async () => {
      const now = JSON.stringify(await still(p));
      const same = now === last;
      last = now;
      return same;
    })
    .toBe(true);
}

for (const viewport of phones) {
  for (const posture of postures) {
    test(
      `"Mover" não mexe nos quadrados entre um toque e outro${posture.told} (${viewport.width}x${viewport.height})`,
      { tag: ["@MR-034", "@RN-21"] },
      async ({ browser }) => {
        test.setTimeout(180_000);
        const name = `Parado ${viewport.width}x${viewport.height} ${posture.told}`;
        const t = await movingTable(browser, name, faces, {
          viewport,
          at: away,
          paint: async (master, table) => {
            await paintRPC(master, table, "MAP_LAYER_WALL", 1, [[3, 6]]);
            const id = await trapRPC(master, table, "Fosso", 5, 7);
            const shown = await callRPC(
              master,
              "meurpg.maps.v1.MapService/SetMapPointRevealed",
              {
                campaignId: table.campaignId,
                mapId: table.mapId,
                pointId: id,
                revealed: true,
              },
            );
            expect(shown.ok(), await shown.text()).toBeTruthy();
          },
        });
        try {
          await openSessionPage(t.p, t.campaignId);
          await posture.prepare(t.m, t.campaignId);
          await t.p.getByRole("button", { name: "Mover", exact: true }).click();
          await expect(
            t.p.getByText("Toque num quadrado destacado"),
          ).toBeVisible();
          await expect(
            t.p
              .getByRole("list", { name: "Legenda do mapa" })
              .getByText(/^Alcance de/),
          ).toBeVisible();
          await posture.opened(t.p);
          // A long legend makes this page taller than the screen: what counts is that a tap does not scroll it.
          const top = () => t.p.evaluate(() => window.scrollTo(0, 0));
          const tap = async (col: number, row: number) => {
            await top();
            await tapSquare(t.p, col, row);
          };
          await top();
          await settled(t.p);
          const before = await still(t.p);
          const go = t.p.getByRole("button", { name: "Mover para cá" });
          const unmoved = async (said: string) => {
            expect(await still(t.p), said).toEqual(before);
            await expect(go).toBeInViewport({ ratio: 1 });
          };
          const good = async () => {
            await tap(4, 7);
            await expect(
              t.p.getByText(/^Mover \d+,\d\s*m$/).first(),
            ).toBeInViewport({ ratio: 1 });
            await expect(go).toBeEnabled();
          };
          const refused = async (col: number, row: number, why: string) => {
            await tap(col, row);
            const alert = t.p.getByRole("alert").filter({ hasText: why });
            await expect(alert.getByText(why)).toBeInViewport({ ratio: 1 });
          };

          await good();
          await unmoved("a good tap");
          await refused(12, 7, "Longe demais");
          await unmoved("a square too far");
          // "+" stays free to press while the refusal is on the page.
          await t.p.getByRole("button", { name: "Aproximar o mapa" }).click();
          await expect
            .poll(async () => (await boxOf(surface(t.p))).width)
            .toBeGreaterThan(before.map.width);
          await t.p.getByRole("button", { name: "Afastar o mapa" }).click();
          await top();
          await unmoved("zoomed and back");
          await refused(3, 5, "Sem caminho reto");
          await unmoved("behind a wall");
          await good();
          await unmoved("a good tap again");
          await tap(5, 7);
          await go.click();
          const back = t.p.getByRole("button", { name: "Voltar", exact: true });
          await expect(back).toBeInViewport({ ratio: 1 });
          await expect(
            t.p.getByRole("button", { name: "Mover assim mesmo" }),
          ).toBeInViewport({ ratio: 1 });
          expect(await still(t.p), "the trap's question").toEqual(before);
          await back.click();
          await unmoved("the question closed");
        } finally {
          await t.done();
        }
      },
    );
  }
}

for (const viewport of phones) {
  test(
    `com um quadrado escolhido, "Mover" não rola a página, e nela e em "Saltar" o botão está à vista e não cobre nada (${viewport.width}x${viewport.height})`,
    { tag: ["@MR-034", "@RN-21"] },
    async ({ browser }) => {
      test.setTimeout(180_000);
      const t = await movingTable(
        browser,
        `Escolhido ${viewport.width}x${viewport.height}`,
        faces,
        { viewport, at: away },
      );
      try {
        await openSessionPage(t.p, t.campaignId);
        await t.p.getByRole("button", { name: "Mover", exact: true }).click();
        for (const [way, title, button] of [
          ["Andar", "Mover Pensantus", "Mover para cá"],
          ["Saltar", "Saltar Pensantus", "Saltar para cá"],
        ]) {
          await pickRadio(t.p, way);
          await expect(t.p.getByRole("heading", { name: title })).toBeVisible();
          await settled(t.p);
          await tapSquare(t.p, 4, 7);
          const go = t.p.getByRole("button", { name: button });
          await expect(go).toBeEnabled();
          await expect(go).toBeInViewport({ ratio: 1 });
          // The button covers nothing of what the page says about the choice.
          const said = await boxOf(
            t.p.getByRole("group", { name: "Sobre o movimento" }),
          );
          expect((await boxOf(go)).y).toBeGreaterThanOrEqual(
            said.y + said.height,
          );
        }
        // At 320 px "Restam" has its own line, under the title.
        const title = await boxOf(
          t.p.getByRole("heading", { name: "Saltar Pensantus" }),
        );
        const left = t.p.locator(".bar__left");
        await expect(left).toHaveText(/^Restam\s\d+,\d\sm$/);
        const under = (await boxOf(left)).y >= title.y + title.height - 0.5;
        expect(under).toBe(viewport.width === 320);
        await pickRadio(t.p, "Andar");
        await expect(
          t.p.getByRole("heading", { name: "Mover Pensantus" }),
        ).toBeVisible();
        await settled(t.p);
        await tapSquare(t.p, 4, 7);
        await expect(
          t.p.getByRole("button", { name: "Mover para cá" }),
        ).toBeEnabled();
        await noScroll(t.p);
      } finally {
        await t.done();
      }
    },
  );
}

/** The first line of the words, inside what the box shows with no scroll of it. */
function firstLineShown(el: Element): boolean {
  const box = el.closest(".move__talk")!;
  const words = document.createRange();
  words.selectNodeContents(el);
  const first = words.getClientRects()[0];
  const shown = box.getBoundingClientRect();
  return (
    box.scrollTop === 0 &&
    first.top >= shown.top - 0.5 &&
    first.bottom <= shown.bottom + 0.5
  );
}

/** Pensantus on a short phone, a Goblin beside him: a walk to (3, 7) leaves its reach. */
for (const width of [390, 320]) {
  test(
    `a primeira linha do aviso de ataque de oportunidade se lê sem rolar o que a página diz (${width}x640)`,
    { tag: ["@MR-034", "@RN-21"] },
    async ({ browser }) => {
      test.setTimeout(180_000);
      const t = await movingTable(browser, `Aviso ${width}x640`, faces, {
        viewport: { width, height: 640 },
        at: {
          Pensantus: [5, 7],
          "Capitão Goblin": [15, 3],
          "Goblin 1": [6, 7],
          "Goblin 2": [15, 11],
        },
      });
      try {
        await openSessionPage(t.p, t.campaignId);
        await t.p.getByRole("button", { name: "Mover", exact: true }).click();
        await tapSquare(t.p, 3, 7);
        const warning = t.p.getByText(/^\s*Sair do alcance do Goblin\s1/);
        await expect(warning).toBeAttached();
        expect(await warning.evaluate(firstLineShown)).toBe(true);
        await expect(
          t.p.getByRole("button", { name: "Mover para cá" }),
        ).toBeInViewport({ ratio: 1 });
      } finally {
        await t.done();
      }
    },
  );
}

test(
  "uma nova escolha mostra o aviso desde o começo, com a caixa rolada antes (390x640)",
  { tag: ["@MR-034", "@RN-21"] },
  async ({ browser }) => {
    test.setTimeout(180_000);
    const t = await movingTable(browser, "Topo da caixa", faces, {
      viewport: { width: 390, height: 640 },
      at: {
        Pensantus: [5, 7],
        "Capitão Goblin": [15, 3],
        "Goblin 1": [6, 7],
        "Goblin 2": [15, 11],
      },
    });
    try {
      await openSessionPage(t.p, t.campaignId);
      await t.p.getByRole("button", { name: "Mover", exact: true }).click();
      await tapSquare(t.p, 3, 7);
      const warning = t.p.getByText(/^\s*Sair do alcance do Goblin\s1/);
      await expect(warning).toBeAttached();
      const box = t.p.locator(".move__talk");
      const scrolled = await box.evaluate((el) => {
        el.scrollTop = el.scrollHeight;
        return el.scrollTop;
      });
      expect(scrolled).toBeGreaterThan(0);
      await tapSquare(t.p, 3, 6);
      await expect.poll(() => warning.evaluate(firstLineShown)).toBe(true);
    } finally {
      await t.done();
    }
  },
);

test(
  "no movimento preparado os dois botões ficam na tela de um celular baixo (390x640)",
  { tag: ["@RN-31", "@RN-21"] },
  async ({ browser }) => {
    test.setTimeout(300_000);
    const t = await readyMapTable(browser, "Preparado baixo", "move", {
      width: 390,
      height: 640,
    });
    try {
      await fireReadied(t.m);
      await moveWindow(t.p).getByTestId("release-to-map").click();
      await expect(
        t.p.getByRole("heading", { name: "Mover Pensantus" }),
      ).toBeVisible();
      for (const name of ["Mover para cá", "Voltar"]) {
        await expect(
          t.p.getByRole("button", { name, exact: true }),
        ).toBeInViewport({ ratio: 1 });
      }
    } finally {
      await t.done();
    }
  },
);
