import { Thermometer } from 'lucide-react';
import type { Temperature } from './types';
import './temperatures.css';

export function TemperaturePanel({ sensors, connected }: { sensors: Temperature[]; connected: boolean }) {
  return <section className="panel temperature-panel" aria-labelledby="temperature-heading">
    <h2 id="temperature-heading"><Thermometer size={19} aria-hidden="true"/>Temperaturas</h2>
    <ul className="temperature-list">
      {connected && sensors.length ? sensors.map((sensor, index) => {
        const critical = Number.isFinite(sensor.critical_celsius) ? sensor.critical_celsius! : 80;
        const high = Number.isFinite(sensor.high_celsius) ? Math.min(sensor.high_celsius!, critical) : Math.min(60, critical);
        const state = sensor.celsius >= critical ? 'hot' : sensor.celsius >= high ? 'warm' : 'cool';
        const label = state === 'hot' ? 'Crítico' : state === 'warm' ? 'Atenção' : 'Normal';
        return <li key={`${sensor.name}:${index}`} className={`temperature-sensor ${state}`}
          title={`${sensor.name}: ${label}. Atenção a partir de ${high} °C; crítico a partir de ${critical} °C.`}>
          <span className="temperature-name">{sensor.name}</span>
          <strong>{sensor.celsius.toLocaleString('pt-BR', { maximumFractionDigits: 1 })} °C</strong>
          <small>{label}</small>
        </li>;
      }) : <li className="muted">{connected ? 'Sensores indisponíveis' : 'Sem conexão com o servidor'}</li>}
    </ul>
  </section>;
}
