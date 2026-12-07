const { expect } = require("chai");
const { ethers } = require("hardhat");
const { time } = require("@nomicfoundation/hardhat-network-helpers");

const id = (s) => ethers.keccak256(ethers.toUtf8Bytes(s));
const A = id("A");
const B = id("B");

describe("SupplierReputation", () => {
  let c, operator, outsider;

  beforeEach(async () => {
    [operator, outsider] = await ethers.getSigners();
    c = await ethers.deployContract("SupplierReputation");
  });

  it("o operador é quem fez o deploy e não pode mudar", async () => {
    expect(await c.operator()).to.equal(operator.address);
    expect(c.interface.getFunction("operator").stateMutability).to.equal("view");
  });

  it("regista uma avaliação, emite o evento e guarda os dados", async () => {
    const order = id("encomenda-1");
    await expect(c.submitRating(A, order, 4))
      .to.emit(c, "RatingSubmitted").withArgs(A, order, 4, 0);

    expect(await c.ratingCount(A)).to.equal(1);
    const r = await c.getRating(A, 0);
    expect(r.score).to.equal(4);
    expect(r.orderRef).to.equal(order);
    expect(r.timestamp).to.equal(await time.latest());
    expect(await c.hasRated(A, order)).to.equal(true);
  });

  it("só o operador regista avaliações", async () => {
    await expect(c.connect(outsider).submitRating(A, id("x"), 5)).to.be.revertedWithCustomError(c, "NotOperator");
    expect(await c.ratingCount(A)).to.equal(0);
  });

  it("recusa notas fora de 1 a 5", async () => {
    for (const bad of [0, 6, 255]) {
      await expect(c.submitRating(A, id("o" + bad), bad)).to.be.revertedWithCustomError(c, "InvalidScore").withArgs(bad);
    }
    for (const ok of [1, 5]) await c.submitRating(A, id("ok" + ok), ok);
    expect(await c.ratingCount(A)).to.equal(2);
  });

  it("uma encomenda só pode ser avaliada uma vez por fornecedor", async () => {
    const order = id("encomenda-1");
    await c.submitRating(A, order, 5);
    await expect(c.submitRating(A, order, 1)).to.be.revertedWithCustomError(c, "AlreadyRated");
    await c.submitRating(B, order, 2); // a mesma encomenda pode avaliar outro fornecedor
    expect(await c.ratingCount(B)).to.equal(1);
  });

  it("calcula a média x100 por fornecedor", async () => {
    expect(await c.averageX100(A)).to.equal(0); // sem avaliações
    for (const [i, s] of [5, 4, 4].entries()) await c.submitRating(A, id("a" + i), s);
    await c.submitRating(B, id("b0"), 1);
    expect(await c.averageX100(A)).to.equal(433); // 13/3 = 4,33
    expect(await c.averageX100(B)).to.equal(100);
  });

  it("o histórico só cresce: avaliações antigas ficam intactas", async () => {
    await c.submitRating(A, id("o0"), 3);
    const before = await c.getRating(A, 0);
    await c.submitRating(A, id("o1"), 5);
    const after = await c.getRating(A, 0);
    expect(after.score).to.equal(before.score);
    expect(after.timestamp).to.equal(before.timestamp);
    expect(after.orderRef).to.equal(before.orderRef);
    expect(await c.ratingCount(A)).to.equal(2);
  });

  it("não existe nenhuma função que altere ou apague avaliações", async () => {
    // Prova a imutabilidade pela interface: a única função que escreve é submitRating.
    const writers = c.interface.fragments
      .filter((f) => f.type === "function" && !["view", "pure"].includes(f.stateMutability))
      .map((f) => f.name);
    expect(writers).to.deep.equal(["submitRating"]);
  });

  it("getRating fora do intervalo falha", async () => {
    await expect(c.getRating(A, 0)).to.be.revertedWithCustomError(c, "IndexOutOfRange");
  });
});
