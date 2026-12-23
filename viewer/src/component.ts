import './element.ts';
import type { NosquareViewer } from './element.ts';

const viewer = document.querySelector<NosquareViewer>('nosquare-viewer')!;
const box = document.querySelector('#lamps')!;
const ready = () => {
  const lamps = viewer.listElements('node').filter((e) => /luminaire/.test(e.type));
  box.replaceChildren(
    ...lamps.map((lamp) => {
      const b = document.createElement('button');
      b.textContent = lamp.name;
      b.setAttribute('aria-pressed', 'false');
      b.addEventListener('click', () => {
        const on = b.getAttribute('aria-pressed') !== 'true';
        b.setAttribute('aria-pressed', String(on));
        viewer.setElementState(lamp.id, { on });
      });
      return b;
    }),
  );
};
viewer.addEventListener('nosquare-ready', ready);
if (viewer.stats) ready();
