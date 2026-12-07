// Gera uma carteira NOVA só para a testnet. Nunca uses uma carteira com fundos reais.
// Guarda a chave privada no .env (que não vai para o Git) e pede ETH de teste ao endereço.
const { Wallet } = require("ethers");

const w = Wallet.createRandom();
console.log("Endereço (público, é este que se dá à faucet):", w.address);
console.log("Chave privada (SECRETA, só para o .env):      ", w.privateKey);
console.log("\nNão publiques a chave privada: nem no Git, nem em capturas de ecrã, nem em conversas.");
