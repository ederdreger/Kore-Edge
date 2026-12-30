// @vitest-environment jsdom
import { afterEach, expect, it } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import { TemperaturePanel } from './temperatures';

afterEach(cleanup);

it('shows unavailable sensors and removes readings when disconnected', () => {
  const { rerender } = render(<TemperaturePanel connected sensors={[]}/>);
  expect(screen.getByText('Sensores indisponíveis')).toBeTruthy();
  rerender(<TemperaturePanel connected sensors={[{ name: 'GPU 0', celsius: 61 }]}/>);
  expect(screen.getByText('61 °C')).toBeTruthy();
  rerender(<TemperaturePanel connected={false} sensors={[{ name: 'GPU 0', celsius: 61 }]}/>);
  expect(screen.getByText('Sem conexão com o servidor')).toBeTruthy();
  expect(screen.queryByText('61 °C')).toBeNull();
});

it('uses hardware limits and the same default states as KoreST', () => {
  const { container } = render(<TemperaturePanel connected sensors={[
    { name: 'CPU <img src=x>', celsius: 59.5 },
    { name: 'GPU 0', celsius: 60 },
    { name: 'GPU 1', celsius: 80 },
    { name: 'CPU package', celsius: 82, high_celsius: 90, critical_celsius: 100 },
    { name: 'NVMe', celsius: 90, high_celsius: 85, critical_celsius: 95 },
  ]}/>);
  expect(screen.getByText('59,5 °C')).toBeTruthy();
  expect([...container.querySelectorAll('.temperature-sensor')].map(n => n.className)).toEqual([
    'temperature-sensor cool', 'temperature-sensor warm', 'temperature-sensor hot',
    'temperature-sensor cool', 'temperature-sensor warm',
  ]);
  expect(screen.getAllByText('Normal')).toHaveLength(2);
  expect(screen.getAllByText('Atenção')).toHaveLength(2);
  expect(screen.getByText('Crítico')).toBeTruthy();
  expect(container.querySelector('img')).toBeNull();
});
