// Copia o ABI do contrato compilado para o serviço Go (que o embute no binário).
const fs = require("fs");
const path = require("path");

const artifact = require("../artifacts/contracts/SupplierReputation.sol/SupplierReputation.json");
const dest = path.join(__dirname, "..", "..", "services", "reputation", "internal", "ethchain", "SupplierReputation.abi.json");
fs.mkdirSync(path.dirname(dest), { recursive: true });
fs.writeFileSync(dest, JSON.stringify(artifact.abi, null, 2) + "\n");
console.log("ABI escrito em", dest);
