# Histórico de versões

## 0.10.0

- Dashboard com temperaturas do servidor e GPUs NVIDIA em °C e estados Normal,
  Atenção e Crítico, seguindo o monitoramento do KoreST.
- Sensores hwmon com fallback para zonas térmicas e limites de hardware.
- NVIDIA em segundo plano, com consulta única, cache, timeout e saída limitada.
- Indisponibilidade explícita; descarte de leituras inválidas ou antigas e
  remoção dos valores quando o painel perde conexão com a API.
- Testes da coleta, cache concorrente, adaptação de dados e interface.
- Atualizada a referência fixa de FFmpeg do CI, cujo download anterior retornava
  HTTP 404, preservando a verificação SHA-256 e os testes de compatibilidade.
