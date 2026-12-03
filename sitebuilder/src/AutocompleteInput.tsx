import React, { useState, useRef } from 'react';
import { WaInput, WaDropdown, WaDropdownItem } from '@awesome.me/webawesome/dist/react';
import { useCanvasItems } from './App';

export default function AutocompleteInput(props) {
  const { pageMetaData } = useCanvasItems();
  const {options, handlePropOnChange, value } = props;
  const [filtered, setFiltered] = useState<string[]>([]);
  const dropdownRef = useRef(null);

  const handleInput = (event: CustomEvent) => {
    const inputVal = event.target.value;
    handlePropOnChange("action", inputVal)

    if (inputVal.trim()) {
      const matches = options.filter(opt =>
        opt.toLowerCase().includes(inputVal.toLowerCase())
      );
      setFiltered(matches);
      dropdownRef.current.open = true;
    } else {
      setFiltered([]);
      dropdownRef.current.open = false;
    }
  };

  const handleSelect = (val: string) => {
    handlePropOnChange("action", val);
    setFiltered([]);
    dropdownRef.current.open = false;
  };

  return (
    <>
     <style>
    {`
      wa-dropdown-item {
        max-width: 200px;
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
    `}
  </style>
    <WaDropdown ref={dropdownRef} >
      <WaInput
        slot="trigger"
        value={value || ''}
        size={"s"}
        onInput={handleInput}
        placeholder="Form Action"
        with-clear
      />
      {filtered.length > 0 &&
        filtered.map(item => (
          <WaDropdownItem key={item} onClick={() => handleSelect(`${pageMetaData.baseUrl}/webhook/${item}`)}>
            {item}
          </WaDropdownItem>
        ))
      }
    </WaDropdown>
    </>
  );
}
