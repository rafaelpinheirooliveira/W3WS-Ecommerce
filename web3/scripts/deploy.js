// Faz o deploy do contrato e guarda o endereço em deployments/<rede>.json (este ficheiro vai para o Git:
// o endereço é público e é o que permite a qualquer pessoa verificar o contrato).
const fs = require("fs");
const path = require("path");
const { ethers, network } = require("hardhat");

async function main() {
  const [deployer] = await ethers.getSigners();
  const balance = await ethers.provider.getBalance(deployer.address);
  console.log(`Rede: ${network.name} | conta: ${deployer.address} | saldo: ${ethers.formatEther(balance)} ETH`);
  if (balance === 0n) {
    throw new Error("A conta não tem ETH de teste. Pede à faucet para o endereço acima e volta a tentar.");
  }

  const contract = await ethers.deployContract("SupplierReputation");
  await contract.waitForDeployment();
  const receipt = await contract.deploymentTransaction().wait();
  const address = await contract.getAddress();

  const info = {
    network: network.name,
    chainId: Number((await ethers.provider.getNetwork()).chainId),
    contract: "SupplierReputation",
    address,
    operator: deployer.address,
    deploymentTx: receipt.hash,
    blockNumber: receipt.blockNumber,
    deployedAt: new Date().toISOString(),
  };
  const dir = path.join(__dirname, "..", "deployments");
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, `${network.name}.json`), JSON.stringify(info, null, 2) + "\n");

  console.log("\nContrato publicado em:", address);
  console.log("Transação:", receipt.hash);
  if (network.name === "sepolia") {
    console.log(`Etherscan: https://sepolia.etherscan.io/address/${address}`);
  }
  console.log("\nPróximo passo: põe REPUTATION_CONTRACT=" + address + " no .env da raiz do projeto.");
}

main().catch((e) => { console.error(e.message); process.exit(1); });
