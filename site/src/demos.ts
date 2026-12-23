/** The example buildings and the views offered next to them. Pages, tests and screenshots all read this list. */
export interface View {
  id: string;
  title: string;
  text: string;
  /** View parameters, see the viewer reference. */
  view: string;
}
export interface Demo {
  building: string;
  name: string;
  /** Used on the cards of the start page. */
  summary: string;
  views: View[];
}

export const demos: Demo[] = [
  {
    building: 'detached-house',
    name: 'Detached house',
    summary: 'A new house with right angles, a heat pump and KNX lighting. Every water run has its valves.',
    views: [
      { id: 'whole', title: 'The whole house', text: 'Two storeys under a pitched roof. Drag to turn, scroll to zoom, click a room to enter it.', view: '' },
      { id: 'water', title: 'All water pipes', text: 'Cold water blue, hot water red, waste water brown. The walls turn transparent.', view: 'layers=plumb:cold_water,plumb:hot_water,plumb:waste_water&mode=xray' },
      {
        id: 'valve',
        title: 'Which valve shuts off the washbasin?',
        text: 'The washbasin in the upstairs bathroom is selected, and the panel names what shuts it off: one valve for cold and one for hot, right under the basin. If they are stuck, the next ones are in the utility room.',
        view: 'storey=s-upper&room=r-bath&layers=plumb:cold_water,plumb:hot_water,plumb:waste_water&mode=xray&sel=n-basin-bath',
      },
      { id: 'stairs', title: 'Section through the stairs', text: 'The house is cut open along the lower flight: 16 risers from the ground floor to the attic storey.', view: 'cutv=x,4955' },
      {
        id: 'knx',
        title: 'Which button switches which lamp?',
        text: 'The green line is the KNX cable. The dashed relations show what acts on what: push button to actuator channel, channel to lamp.',
        view: 'layers=net:knx&mode=xray&controls=1',
      },
      { id: 'room', title: 'One room with its dimensions', text: 'The kitchen alone, seen from above, with the length of every wall.', view: 'storey=s-ground&room=r-kitchen&view=top&dims=1' },
      {
        id: 'source',
        title: 'Measured or taken from the plan?',
        text: 'Orange means read off the plan, pink means assumed. Nobody has measured this house yet, and the model says so.',
        view: 'color=provenance&cover=0',
      },
    ],
  },
  {
    building: 'terraced-house',
    name: 'Old terraced house',
    summary: 'Narrow, crooked, surveyed by hand. A sloping floor, a leaning wall and heating pipes under raw joists.',
    views: [
      { id: 'whole', title: 'The whole house', text: 'Ground floor of brick, half-timbering above, no right angles. Drag to turn, scroll to zoom, click a room to enter it.', view: '' },
      { id: 'plan', title: 'How crooked is it?', text: 'The ground floor from above. The walls are drawn as measured, not straightened.', view: 'storey=s-ground&view=top&cover=0' },
      { id: 'water', title: 'All water pipes', text: 'Cold water blue, hot water red, waste water brown, from the street to the upstairs bathroom.', view: 'layers=plumb:cold_water,plumb:hot_water,plumb:waste_water&mode=xray' },
      {
        id: 'valve',
        title: 'Which valve shuts off the washbasin?',
        text: 'The washbasin in the ground floor washroom is selected. The panel names one valve for cold and one for hot, right under it.',
        view: 'storey=s-ground&room=r-washroom&layers=plumb:cold_water,plumb:hot_water,plumb:waste_water&mode=xray&sel=n-basin-ground',
      },
      {
        id: 'joists',
        title: 'Heating pipes under the raw joists',
        text: 'The kitchen ceiling is still open. The heating pipes run below the joists today. A new route above the future ceiling is already recorded as planned.',
        view: 'storey=s-ground&room=r-kitchen&layers=hvac:heating_circuit&mode=xray&states=existing,under_construction,planned',
      },
      { id: 'stairs', title: 'Section through the stairs', text: 'A steep flight below, winders above.', view: 'cutv=y,5400' },
      { id: 'room', title: 'One room with its dimensions', text: 'The parlour with its boxed-in beam. All four walls have a different length.', view: 'storey=s-ground&room=r-parlour&view=top&dims=1' },
      {
        id: 'source',
        title: 'Measured, or taken from the plan?',
        text: 'Green was measured on site. Pink is assumed: for these outside walls no measurement says how thick they are.',
        view: 'color=provenance&cover=0',
      },
    ],
  },
  {
    building: 'office',
    name: 'Office building',
    summary: '98 by 25 metres, three storeys, 118 rooms, an atrium, ventilation and cooling. The same file format, at another size.',
    views: [
      { id: 'whole', title: 'The whole building', text: 'Three storeys on an axis grid, with a glazed atrium in the middle. Drag to turn, scroll to zoom.', view: '' },
      { id: 'atrium', title: 'Section through the atrium', text: 'Cut lengthwise: the open stairs, the two-storey entrance hall and the glass roof.', view: 'cutv=y,11500' },
      { id: 'water', title: 'All water pipes', text: 'Every pipe between the plant room and the washrooms on all storeys.', view: 'layers=plumb:cold_water,plumb:hot_water,plumb:waste_water&mode=xray' },
      {
        id: 'valve',
        title: 'Which valve shuts off this washbasin?',
        text: 'One of many washbasins on the ground floor is selected. The panel names its valves.',
        view: 'storey=s-level-0&room=r-wc-women-w-0&layers=plumb:cold_water,plumb:hot_water,plumb:waste_water&mode=xray&sel=n-basin-w-0-4',
      },
      { id: 'air', title: 'Ventilation and extract air', text: 'Supply air and extract air of both halves, from the rooftop units down to the rooms.', view: 'group=ventilation' },
      { id: 'explode', title: 'Storeys pulled apart', text: 'The same building with the storeys lifted off each other.', view: 'explode=1&cover=0' },
      { id: 'room', title: 'One room with its dimensions', text: 'A meeting room on the first floor.', view: 'storey=s-level-1&room=r-south-1-1&view=top&dims=1' },
    ],
  },
];

export const demo = (building: string): Demo => {
  const found = demos.find((d) => d.building === building);
  if (!found) throw new Error(`no demo for ${building}`);
  return found;
};
export const BASE = '/nosquare/';
export const fullView = (building: string, view: string) => `${BASE}viewer/?building=${building}&lang=en${view ? `#${view}` : ''}`;
