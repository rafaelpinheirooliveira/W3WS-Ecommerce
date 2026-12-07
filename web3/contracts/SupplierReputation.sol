// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @title Registo imutável de avaliações de fornecedores
/// @notice O operador do marketplace regista avaliações (1 a 5) e ninguém, nem o operador,
///         as consegue alterar ou apagar depois: o contrato não tem nenhuma função que o permita.
///         O valor está na imutabilidade e na auditabilidade do histórico, não em descentralizar
///         o negócio: o operador continua a decidir QUE avaliações regista.
contract SupplierReputation {
    struct Rating {
        uint8 score;      // 1 a 5
        uint64 timestamp; // segundos (hora do bloco)
        bytes32 orderRef; // keccak256 do id da encomenda: liga a avaliação à encomenda sem expor dados pessoais
    }

    uint8 public constant MIN_SCORE = 1;
    uint8 public constant MAX_SCORE = 5;

    /// Conta do marketplace; definida no deploy e nunca mais alterada.
    address public immutable operator;

    mapping(bytes32 => Rating[]) private ratings;           // fornecedor => histórico (só se acrescenta)
    mapping(bytes32 => uint256) private scoreSum;           // fornecedor => soma das notas
    mapping(bytes32 => mapping(bytes32 => bool)) private rated; // fornecedor => encomenda => já avaliada

    event RatingSubmitted(bytes32 indexed supplier, bytes32 indexed orderRef, uint8 score, uint256 index);

    error NotOperator();
    error InvalidScore(uint8 score);
    error AlreadyRated(bytes32 supplier, bytes32 orderRef);
    error IndexOutOfRange(uint256 index, uint256 count);

    constructor() {
        operator = msg.sender;
    }

    /// @param supplier   identificador do fornecedor: keccak256 do código ("A", "B")
    /// @param orderRef   identificador da encomenda avaliada
    /// @param score      nota de 1 a 5
    function submitRating(bytes32 supplier, bytes32 orderRef, uint8 score) external {
        if (msg.sender != operator) revert NotOperator();
        if (score < MIN_SCORE || score > MAX_SCORE) revert InvalidScore(score);
        if (rated[supplier][orderRef]) revert AlreadyRated(supplier, orderRef);

        rated[supplier][orderRef] = true;
        scoreSum[supplier] += score;
        ratings[supplier].push(Rating(score, uint64(block.timestamp), orderRef));

        emit RatingSubmitted(supplier, orderRef, score, ratings[supplier].length - 1);
    }

    function ratingCount(bytes32 supplier) external view returns (uint256) {
        return ratings[supplier].length;
    }

    /// Média multiplicada por 100 (por exemplo 433 = 4,33), porque a EVM não tem decimais.
    function averageX100(bytes32 supplier) external view returns (uint256) {
        uint256 n = ratings[supplier].length;
        return n == 0 ? 0 : (scoreSum[supplier] * 100) / n;
    }

    function getRating(bytes32 supplier, uint256 index) external view returns (Rating memory) {
        uint256 n = ratings[supplier].length;
        if (index >= n) revert IndexOutOfRange(index, n);
        return ratings[supplier][index];
    }

    function hasRated(bytes32 supplier, bytes32 orderRef) external view returns (bool) {
        return rated[supplier][orderRef];
    }
}
