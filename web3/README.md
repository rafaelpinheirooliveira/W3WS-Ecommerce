# web3: contrato SupplierReputation (R9)

Contrato Solidity que guarda as avaliações (1 a 5) dos fornecedores numa testnet. O serviço Go
`services/reputation` é a ponte entre o marketplace e o contrato.

## Porquê um contrato (e o que ele NÃO resolve)

- O contrato só tem uma função que escreve (`submitRating`) e nenhuma que altere ou apague: o histórico
  só cresce e qualquer pessoa o pode verificar. É essa a garantia: **o operador do marketplace não consegue
  alterar o histórico em silêncio.**
- Não descentraliza o negócio: quem regista as avaliações continua a ser o operador (conta `operator`,
  fixada no deploy). Um operador desonesto podia deixar de registar avaliações más; o contrato não o impede,
  só impede que as já registadas sejam reescritas.
- Valor modesto, como o protocolo prevê para este caso de uso.

## Comandos

```powershell
cd web3
npm ci                 # instala as dependências (versões fixadas no package-lock.json)
npm test               # 9 testes numa blockchain local em memória, sem rede nem custos
```

## Deploy na Sepolia (feito uma vez, por ti)

1. `npm run wallet`: gera uma carteira nova. Guarda a chave privada em `web3/.env` (`DEPLOYER_PRIVATE_KEY`).
2. Pede ETH de teste ao **endereço** (não à chave) numa faucet da Sepolia (lista em ethereum.org/developers/docs/networks).
3. Copia `.env.example` para `.env` e define `SEPOLIA_RPC_URL`.
4. `npm run deploy:sepolia`: publica o contrato e escreve `deployments/sepolia.json` (vai para o Git).
5. Põe o endereço impresso em `REPUTATION_CONTRACT` no `.env` da raiz do projeto.

A conta que faz o deploy fica como `operator`. A MESMA chave privada tem de ir para `OPERATOR_PRIVATE_KEY`
no `.env` da raiz, para o serviço `reputation` poder registar avaliações. Sem essa chave o serviço
arranca em modo só de leitura.

## Se mudares o contrato

`npm run compile && npm run export-abi` atualiza o ABI embutido no serviço Go.
